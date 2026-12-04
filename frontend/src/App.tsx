import { useEffect } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";

import { useAuthStore } from "./studio/auth/authStore";
import { AuthGuard } from "./studio/auth/AuthGuard";
import { LoginView } from "./studio/auth/LoginView";
import { StudioLayout } from "./studio/StudioLayout";
import { ModalHost } from "./studio/ui/ModalHost";

export default function App() {
  const refresh = useAuthStore((state) => state.refresh);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return (
    <BrowserRouter basename="/admin">
      <Routes>
        <Route path="/login" element={<LoginView />} />
        <Route
          path="/*"
          element={
            <AuthGuard>
              <StudioLayout />
            </AuthGuard>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <ModalHost />
    </BrowserRouter>
  );
}
