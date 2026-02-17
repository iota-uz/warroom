import { useEffect } from "react";
import { Switch, Route, useLocation, Router } from "wouter";
import { useHashLocation } from "wouter/use-hash-location";
import { LandingScreen } from "./components/landing/LandingScreen";
import { DebatePage } from "./pages/DebatePage";
import { SessionListPage } from "./pages/SessionListPage";
import { SessionDetailPage } from "./pages/SessionDetailPage";
import { PageShell } from "./layouts/PageShell";

declare global {
  interface Window {
    electronAPI: import("../../preload/index").ElectronAPI;
  }
}

export function App() {
  return (
    <Router hook={useHashLocation}>
      <AppRoutes />
    </Router>
  );
}

function AppRoutes() {
  const [, navigate] = useLocation();

  // Listen for navigation events from native menu
  useEffect(() => {
    return window.electronAPI.onNavigate((path) => {
      navigate(path);
    });
  }, [navigate]);

  return (
    <>
      {/* Draggable title bar region for macOS hiddenInset title bar */}
      <div className="titlebar-drag fixed top-0 left-0 right-0 h-9 z-50" />

      <Switch>
        <Route path="/" component={LandingScreen} />
        <Route path="/debate" component={DebatePage} />
        <Route path="/sessions" component={SessionListPage} />
        <Route path="/sessions/:id" component={SessionDetailPage} />
        <Route>
          <PageShell centered>
            <p className="text-muted font-display tracking-wider">
              404 &mdash; NOT FOUND
            </p>
          </PageShell>
        </Route>
      </Switch>
    </>
  );
}
