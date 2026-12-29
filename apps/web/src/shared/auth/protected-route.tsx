import { Navigate, Outlet, useLocation } from "react-router-dom";
import { useAuth } from "@/entities/user/use-auth";
import { Button } from "@/shared/ui/button";
import { Spinner } from "@/shared/ui/spinner";

export function ProtectedRoute() {
  const { user, loading, endReason, unreachable, retry } = useAuth();
  const location = useLocation();

  if (loading) return <Spinner />;
  if (unreachable) {
    return (
      <div role="alert" className="flex min-h-screen flex-col items-center justify-center gap-3 text-sm">
        <span className="font-medium">The server cannot be reached.</span>
        <span className="text-muted-foreground">Nothing is wrong with your session. Try again in a moment.</span>
        <Button variant="outline" size="sm" onClick={retry}>
          Try again
        </Button>
      </div>
    );
  }
  if (!user) {
    const from = endReason === "expired" ? location.pathname + location.search : undefined;
    return <Navigate to="/login" replace state={from ? { from } : undefined} />;
  }

  if (user.mustChangePassword && location.pathname !== "/profile") {
    return <Navigate to="/profile" replace />;
  }

  return <Outlet />;
}
