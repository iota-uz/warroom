import { contextBridge, ipcRenderer } from "electron";

export interface ElectronAPI {
  debate: {
    initialize(params: {
      topic?: string;
      preset?: string;
      cheap?: boolean;
      sessionId?: string;
    }): Promise<unknown>;
    submitTopic(topic: string): Promise<void>;
    answerUser(toolCallID: string, answer: string): Promise<void>;
    forceVote(): Promise<void>;
    operatorMessage(message: string): Promise<void>;
    shutdown(): Promise<void>;
    onNotification(callback: (method: string, params: unknown) => void): () => void;
  };
  getConfig(): Promise<unknown>;
  listSessions(): Promise<unknown>;
  getSession(id: string): Promise<unknown>;
  openSessionsFolder(): Promise<void>;
  restartBackend(): Promise<void>;
  setApiKey(apiKey: string): Promise<void>;
  saveFile(filename: string, content: string): Promise<string | null>;
  quit(): Promise<void>;
  platform: string;
  onNavigate(callback: (path: string) => void): () => void;
  onUpdateDownloaded(callback: (version: string) => void): () => void;
  onBackendExited(callback: () => void): () => void;
}

const electronAPI: ElectronAPI = {
  debate: {
    initialize: (params) => ipcRenderer.invoke("debate:initialize", params),
    submitTopic: (topic) => ipcRenderer.invoke("debate:submitTopic", topic),
    answerUser: (toolCallID, answer) =>
      ipcRenderer.invoke("debate:answerUser", toolCallID, answer),
    forceVote: () => ipcRenderer.invoke("debate:forceVote"),
    operatorMessage: (message) => ipcRenderer.invoke("debate:operatorMessage", message),
    shutdown: () => ipcRenderer.invoke("debate:shutdown"),
    onNotification: (callback) => {
      const handler = (
        _event: Electron.IpcRendererEvent,
        method: string,
        params: unknown
      ) => {
        callback(method, params);
      };
      ipcRenderer.on("go:notification", handler);
      return () => ipcRenderer.removeListener("go:notification", handler);
    },
  },
  getConfig: () => ipcRenderer.invoke("config:get"),
  listSessions: () => ipcRenderer.invoke("sessions:list"),
  getSession: (id) => ipcRenderer.invoke("sessions:get", id),
  openSessionsFolder: () => ipcRenderer.invoke("app:openSessionsFolder"),
  restartBackend: () => ipcRenderer.invoke("app:restartBackend"),
  setApiKey: (apiKey) => ipcRenderer.invoke("app:setApiKey", apiKey),
  saveFile: (filename, content) => ipcRenderer.invoke("app:saveFile", filename, content),
  quit: () => ipcRenderer.invoke("app:quit"),
  platform: process.platform,
  onNavigate: (callback) => {
    const handler = (_event: Electron.IpcRendererEvent, path: string) => {
      callback(path);
    };
    ipcRenderer.on("navigate", handler);
    return () => ipcRenderer.removeListener("navigate", handler);
  },
  onUpdateDownloaded: (callback) => {
    const handler = (_event: Electron.IpcRendererEvent, version: string) => {
      callback(version);
    };
    ipcRenderer.on("update:downloaded", handler);
    return () => ipcRenderer.removeListener("update:downloaded", handler);
  },
  onBackendExited: (callback) => {
    const handler = () => {
      callback();
    };
    ipcRenderer.on("backend-exited", handler);
    return () => ipcRenderer.removeListener("backend-exited", handler);
  },
};

contextBridge.exposeInMainWorld("electronAPI", electronAPI);
