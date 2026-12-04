// Blocks the studio until the session state is known; reacts to 401
// events dispatched by the API client.
import { useEffect } from "react";
import { Navigate, useLocation } from "react-router-dom";

import { useAuthStore } from "./authStore";

export function AuthGuard({ children }: { children: React.ReactNode }) {
  const user = useAuthStore((state) => state.user);
  const ready = useAuthStore((state) => state.ready);
  const refresh = useAuthStore((state) => state.refresh);
  const location = useLocation();

  useEffect(() => {
    const onUnauthorized = () => {
      void refresh();
    };
    window.addEventListener("tonkago:unauthorized", onUnauthorized);
    return () => window.removeEventListener("tonkago:unauthorized", onUnauthorized);
  }, [refresh]);

  if (!ready) {
    return <div className="studio-loading">Lade …</div>;
  }
  if (!user) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  return <>{children}</>;
}
