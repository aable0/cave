import { useEffect } from "react";

/** Sets the tab title to `<title> – Cave`, or just `Cave`. */
export function useDocumentTitle(title?: string | null): void {
  useEffect(() => {
    document.title = title ? `${title} – Cave` : "Cave";
  }, [title]);
}
