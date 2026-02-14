const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('warroom', {
  getServerPort: () => ipcRenderer.invoke('get-server-port'),
});
