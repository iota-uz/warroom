import { useEffect, useState } from "react";

/**
 * Returns elapsed seconds since startedAtUnix (millis), ticking every 1s.
 * Resyncs from startedAtUnix on each tick to avoid drift.
 */
export function useElapsedTimer(
  startedAtUnix: number | undefined,
  active: boolean,
): number {
  const [elapsed, setElapsed] = useState(0);

  useEffect(() => {
    if (!active || !startedAtUnix) {
      setElapsed(0);
      return;
    }

    const tick = () => {
      setElapsed(Math.floor((Date.now() - startedAtUnix) / 1000));
    };
    tick();
    const id = setInterval(tick, 1000);
    return () => clearInterval(id);
  }, [startedAtUnix, active]);

  return elapsed;
}
