const { app, BrowserWindow, ipcMain } = require('electron');
const { spawn } = require('child_process');
const path = require('path');
const fs = require('fs');

let mainWindow;
let serverProcess;
let serverPort;

// Find the Go server binary.
function findServerBinary() {
  // Development: look for built binary next to electron/
  const devPath = path.join(__dirname, '..', 'warroom-server');
  if (fs.existsSync(devPath)) return devPath;

  // Packaged: extraResources
  const resourcePath = path.join(process.resourcesPath, 'warroom-server');
  if (fs.existsSync(resourcePath)) return resourcePath;

  return null;
}

function startServer() {
  return new Promise((resolve, reject) => {
    const binary = findServerBinary();
    if (!binary) {
      reject(new Error('warroom-server binary not found. Run "just build-server" first.'));
      return;
    }

    // Set CWD to the project root (parent of electron/).
    const cwd = path.join(__dirname, '..');

    serverProcess = spawn(binary, [], {
      cwd,
      env: { ...process.env },
      stdio: ['pipe', 'pipe', 'pipe'],
    });

    let portReceived = false;

    serverProcess.stdout.on('data', (data) => {
      const line = data.toString().trim();
      if (!portReceived) {
        const port = parseInt(line, 10);
        if (!isNaN(port)) {
          portReceived = true;
          serverPort = port;
          resolve(port);
          return;
        }
      }
      console.log('[server]', line);
    });

    serverProcess.stderr.on('data', (data) => {
      console.error('[server]', data.toString().trim());
    });

    serverProcess.on('error', (err) => {
      if (!portReceived) reject(err);
    });

    serverProcess.on('close', (code) => {
      console.log(`[server] exited with code ${code}`);
      if (!portReceived) reject(new Error(`Server exited with code ${code}`));
    });

    // Timeout after 10 seconds.
    setTimeout(() => {
      if (!portReceived) reject(new Error('Server start timeout'));
    }, 10000);
  });
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1200,
    height: 800,
    minWidth: 600,
    minHeight: 400,
    title: 'War Room',
    titleBarStyle: 'hiddenInset',
    backgroundColor: '#1a1b26',
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });

  mainWindow.loadFile(path.join(__dirname, 'renderer.html'));

  mainWindow.on('closed', () => {
    mainWindow = null;
  });
}

app.whenReady().then(async () => {
  try {
    const port = await startServer();
    console.log(`Server started on port ${port}`);
    createWindow();

    // Pass the port to the renderer via IPC.
    ipcMain.handle('get-server-port', () => port);
  } catch (err) {
    console.error('Failed to start server:', err.message);
    // Start without server — show error in UI.
    createWindow();
    ipcMain.handle('get-server-port', () => null);
  }
});

app.on('window-all-closed', () => {
  if (serverProcess) {
    serverProcess.kill('SIGTERM');
  }
  app.quit();
});

app.on('before-quit', () => {
  if (serverProcess) {
    serverProcess.kill('SIGTERM');
  }
});
