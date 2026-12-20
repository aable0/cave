// Shared control styles. Every control is at least 44px tall: the minimum
// comfortable touch target on an iPhone.

const control =
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-md px-4 text-[0.9375rem] font-semibold " +
  "transition-colors disabled:cursor-not-allowed disabled:opacity-50";

export const button = {
  /** The one lamp-coloured action on a screen. */
  primary: `${control} bg-lamp text-ink hover:bg-lamp-bright`,
  /** Saves an inline form. Chalk, not lamp: Play may be on screen beside it. */
  strong: `${control} bg-chalk text-ground hover:bg-white`,
  secondary: `${control} border border-line text-chalk hover:bg-raised`,
  quiet: `${control} text-muted hover:bg-raised hover:text-chalk`,
  danger: `${control} border border-danger/50 text-danger hover:bg-danger/10`,
} as const;

const input =
  "block rounded-md border border-line bg-surface px-3.5 text-base text-chalk " +
  "placeholder:text-faint focus:border-lamp focus:outline-none focus-visible:outline-none";

/** Text inputs are 16px so iOS Safari does not zoom the page on focus. */
export const textInput = `${input} min-h-12 w-full`;

/** For inputs in a row with 44px buttons. Has no width: add one where it is used. */
export const textInputCompact = `${input} min-h-11`;
