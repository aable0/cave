import { useEffect, useId, useRef, type ReactNode } from "react";
import { CloseIcon } from "./Icons";

interface ModalProps {
  title: string;
  /** Called for Escape, a backdrop click and the close button. */
  onClose(): void;
  /** While true the dialog cannot be dismissed (an upload or delete is running). */
  busy?: boolean;
  children: ReactNode;
}

/**
 * A modal built on the native <dialog>: showModal() provides the focus trap,
 * Escape handling, the backdrop and inert page content. Render it only while
 * it should be open. Put `data-autofocus` on the control that should have
 * focus when it opens.
 */
export function Modal({ title, onClose, busy = false, children }: ModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (!dialog.open) dialog.showModal();
    // showModal() focuses the first control, which is the close button.
    // A dialog can mark a better starting point with data-autofocus.
    dialog.querySelector<HTMLElement>("[data-autofocus]")?.focus();
    return () => dialog.close();
  }, []);

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault(); // closing is the parent's decision
        if (!busy) onClose();
      }}
      onClick={(event) => {
        // The dialog element itself is only hit on its backdrop.
        if (event.target === event.currentTarget && !busy) onClose();
      }}
      className="m-auto max-h-[calc(100dvh-2rem-var(--safe-top)-var(--safe-bottom))] w-[min(28rem,calc(100vw-2rem-var(--safe-left)-var(--safe-right)))] rounded-lg border border-line bg-surface p-0 text-chalk shadow-2xl shadow-black/60 backdrop:bg-black/65"
    >
      <div className="p-5 sm:p-6">
        <div className="mb-5 flex items-start justify-between gap-4">
          <h2 id={titleId} className="text-xl font-semibold font-stretch-semi-condensed">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            aria-label="Close"
            className="-m-2.5 grid size-11 shrink-0 place-items-center rounded-md text-muted hover:bg-raised hover:text-chalk disabled:opacity-40"
          >
            <CloseIcon />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
