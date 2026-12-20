import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AudioPlayer } from "./components/AudioPlayer";
import { Spinner } from "./components/Icons";
import { button } from "./components/ui";
import { AuthProvider, useAuth } from "./context/AuthContext";
import { PlayerProvider } from "./context/PlayerContext";
import { useLibrary } from "./lib/useLibrary";
import { DemoDetailPage } from "./pages/DemoDetail";
import { LibraryPage } from "./pages/Library";
import { LoginPage } from "./pages/Login";

export function App() {
  return (
    <AuthProvider>
      <AuthGate />
    </AuthProvider>
  );
}

/** Decides between the login screen and the app from the session check. */
function AuthGate() {
  const { status, retry } = useAuth();

  if (status === "checking") {
    return (
      <div className="grid min-h-dvh place-items-center text-muted" role="status" aria-label="Loading Cave">
        <Spinner size={28} />
      </div>
    );
  }
  if (status === "unreachable") {
    return (
      <div className="grid min-h-dvh place-items-center px-6">
        <div className="max-w-sm">
          <h1 className="text-2xl font-semibold font-stretch-semi-condensed">Can't reach Cave</h1>
          <p className="mt-2 text-muted">
            The server didn't answer. Check that it is running and that this device can reach it.
          </p>
          <button type="button" onClick={retry} className={`${button.primary} mt-6`}>
            Try again
          </button>
        </div>
      </div>
    );
  }
  if (status === "out") return <LoginPage />;

  // PlayerProvider lives only inside a session: logging out (or a 401)
  // unmounts it, which stops playback and drops the stream.
  return (
    <PlayerProvider>
      <BrowserRouter>
        <Shell />
      </BrowserRouter>
    </PlayerProvider>
  );
}

/**
 * The logged-in app: routed pages plus the docked player. The player sits
 * outside <Routes>, so navigating never remounts it.
 */
function Shell() {
  const library = useLibrary();

  return (
    <>
      {/* Bottom padding grows by the player's height while a track is loaded. */}
      {/* Top padding clears the status bar when installed to the home screen. */}
      <main className="page-x mx-auto w-full max-w-3xl pt-[calc(var(--safe-top)+1.25rem)] pb-[calc(var(--player-height,0px)+var(--safe-bottom)+3rem)] sm:pt-[calc(var(--safe-top)+2rem)]">
        <Routes>
          <Route path="/" element={<LibraryPage library={library} />} />
          <Route path="/demos/:id" element={<DemoDetailPage onDeleted={library.remove} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <AudioPlayer />
    </>
  );
}
