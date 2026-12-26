import { Navigate, Outlet, useLocation } from "react-router-dom";
import { useAuth } from "@/entities/user/use-auth";
import { Spinner } from "@/shared/ui/spinner";

export function ProtectedRoute() {
  const { user, loading } = useAuth();
  const location = useLocation();

  if (loading) return <Spinner />;
  if (!user) return <Navigate to="/login" replace />;

  if (user.mustChangePassword && location.pathname !== "/profile") {
    return <Navigate to="/profile" replace />;
  }

  return <Outlet />;
}
