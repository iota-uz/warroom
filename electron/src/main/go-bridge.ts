import { spawn, ChildProcess } from "node:child_process";
import { createInterface, Interface } from "node:readline";
import path from "node:path";
import { app } from "electron";

export interface JsonRpcRequest {
  jsonrpc: "2.0";
  id: number;
  method: string;
  params?: unknown;
}

export interface JsonRpcResponse {
  jsonrpc: "2.0";
  id: number | null;
  result?: unknown;
  error?: { code: number; message: string; data?: unknown };
}

export interface JsonRpcNotification {
  jsonrpc: "2.0";
  method: string;
  params?: unknown;
}

type PendingRequest = {
  resolve: (value: unknown) => void;
  reject: (reason: Error) => void;
};

const DEFAULT_REQUEST_TIMEOUT_MS = 120_000; // 2 minutes

export class GoBridge {
  private process: ChildProcess | null = null;
  private readline: Interface | null = null;
  private nextId = 1;
  private pending = new Map<number, PendingRequest>();
  private notificationHandler: ((method: string, params: unknown) => void) | null = null;
  private onExit: (() => void) | null = null;

  /** Resolve the path to the Go binary. */
  private resolveBinaryPath(): string {
    const isPackaged = app.isPackaged;

    if (isPackaged) {
      // In packaged app, the binary is in resources/
      const resourcesPath = process.resourcesPath;
      const binaryName = process.platform === "win32" ? "warroom.exe" : "warroom";
      return path.join(resourcesPath, binaryName);
    }

    // In dev mode, look for a locally built binary
    const rootDir = path.resolve(__dirname, "../../..");
    const binaryName = process.platform === "win32" ? "warroom.exe" : "warroom";
    return path.join(rootDir, binaryName);
  }

  /** Start the Go process. */
  start(opts: { cheap?: boolean; apiKey?: string } = {}): void {
    if (this.process) {
      this.kill();
    }

    const binaryPath = this.resolveBinaryPath();
    const args = ["stdio"];
    if (opts.cheap) {
      args.push("--cheap");
    }

    const env: Record<string, string> = { ...process.env as Record<string, string> };
    if (opts.apiKey) {
      env.OPENROUTER_API_KEY = opts.apiKey;
    }
    // Use userData for session storage in packaged app
    if (app.isPackaged) {
      env.WARROOM_DIR = path.join(app.getPath("userData"), "sessions");
    }

    this.process = spawn(binaryPath, args, {
      stdio: ["pipe", "pipe", "pipe"],
      env,
    });

    this.readline = createInterface({ input: this.process.stdout! });

    this.readline.on("line", (line: string) => {
      this.handleLine(line);
    });

    this.process.stderr?.on("data", (data: Buffer) => {
      console.error("[go-bridge stderr]", data.toString());
    });

    this.process.on("exit", (code) => {
      console.log(`[go-bridge] process exited with code ${code}`);
      this.cleanup();
      this.onExit?.();
    });

    this.process.on("error", (err) => {
      console.error("[go-bridge] process error:", err);
      this.cleanup();
      this.onExit?.();
    });
  }

  /** Send a JSON-RPC request and wait for the response. */
  async request(method: string, params?: unknown, timeoutMs?: number): Promise<unknown> {
    if (!this.process?.stdin?.writable) {
      throw new Error("Go process not running");
    }

    const id = this.nextId++;
    const req: JsonRpcRequest = {
      jsonrpc: "2.0",
      id,
      method,
      params,
    };

    const timeout = timeoutMs ?? DEFAULT_REQUEST_TIMEOUT_MS;

    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`Request "${method}" timed out after ${timeout}ms`));
      }, timeout);

      this.pending.set(id, {
        resolve: (value) => {
          clearTimeout(timer);
          resolve(value);
        },
        reject: (reason) => {
          clearTimeout(timer);
          reject(reason);
        },
      });

      const line = JSON.stringify(req) + "\n";
      this.process!.stdin!.write(line, (err) => {
        if (err) {
          clearTimeout(timer);
          this.pending.delete(id);
          reject(err);
        }
      });
    });
  }

  /** Set the notification handler. */
  onNotification(handler: (method: string, params: unknown) => void): void {
    this.notificationHandler = handler;
  }

  /** Set the exit handler. */
  onProcessExit(handler: () => void): void {
    this.onExit = handler;
  }

  /** Kill the Go process. */
  kill(): void {
    if (this.process) {
      this.process.kill("SIGTERM");
      this.cleanup();
    }
  }

  /** Whether the process is running. */
  get isRunning(): boolean {
    return this.process !== null && !this.process.killed;
  }

  private handleLine(line: string): void {
    let msg: JsonRpcResponse | JsonRpcNotification;
    try {
      msg = JSON.parse(line);
    } catch {
      console.error("[go-bridge] invalid JSON:", line);
      return;
    }

    // Check if it's a response (has id) or notification (has method, no id)
    if ("id" in msg && msg.id !== null && msg.id !== undefined) {
      const resp = msg as JsonRpcResponse;
      const pending = this.pending.get(resp.id as number);
      if (pending) {
        this.pending.delete(resp.id as number);
        if (resp.error) {
          pending.reject(new Error(resp.error.message));
        } else {
          pending.resolve(resp.result);
        }
      }
    } else if ("method" in msg) {
      const notif = msg as JsonRpcNotification;
      this.notificationHandler?.(notif.method, notif.params);
    }
  }

  private cleanup(): void {
    this.readline?.close();
    this.readline = null;
    this.process = null;
    // Reject all pending requests (reject() clears individual timers)
    for (const [, pending] of this.pending) {
      pending.reject(new Error("Go process terminated"));
    }
    this.pending.clear();
  }
}
