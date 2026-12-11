import type { ModuleHost } from '@prusa/connect-ui/slots';

let held: ModuleHost | undefined;

/** Called once by the setup function with the host it was given. */
export const holdHost = (host: ModuleHost): void => {
  if (host.signal.aborted) return;
  held = host;
  host.signal.addEventListener(
    'abort',
    () => {
      if (held === host) held = undefined;
    },
    { once: true },
  );
};

/** The host a component reads. */
export const heldHost = (): ModuleHost => {
  if (!held) throw new Error('the openprinttag module drew before its setup ran');
  return held;
};
