import { useEffect } from "react";
import { Switch, Route, useLocation } from "wouter";
import { LandingScreen } from "./components/landing/LandingScreen";
import { DebatePage } from "./pages/DebatePage";
import { SessionListPage } from "./pages/SessionListPage";
import { SessionDetailPage } from "./pages/SessionDetailPage";

declare global {
  interface Window {
    electronAPI: import("../../preload/index").ElectronAPI;
  }
}

export function App() {
  const [, navigate] = useLocation();

  // Listen for navigation events from native menu
  useEffect(() => {
    return window.electronAPI.onNavigate((path) => {
      navigate(path);
    });
  }, [navigate]);

  return (
    <Switch>
      <Route path="/" component={LandingScreen} />
      <Route path="/debate" component={DebatePage} />
      <Route path="/sessions" component={SessionListPage} />
      <Route path="/sessions/:id" component={SessionDetailPage} />
      <Route>
        <div className="min-h-screen bg-dot-grid flex items-center justify-center">
          <p className="text-muted font-display tracking-wider">
            404 &mdash; NOT FOUND
          </p>
        </div>
      </Route>
    </Switch>
  );
}
