/** Which option to show: the label it has on the screen, or its key in a registry. */
export interface Wanted { label: string; key?: string; tab?: string }

const seen = (el: Element) => el.getClientRects().length > 0;
/** A label without the star of a required field. */
const words = (el: Element) => (el.textContent ?? '').replace(/\s*\*\s*$/, '').trim();
const NAMES = 'label, legend, .mantine-Switch-label, .mantine-Checkbox-label';
const BOXES = '[data-option], fieldset, .mantine-InputWrapper-root, .mantine-Switch-root, .mantine-Checkbox-root';
const FIELDS = 'input:not([type=hidden], :disabled), textarea:not(:disabled), button:not(:disabled, .kt-info)';

/** The option with its label, and what the cursor goes into. */
function find(root: Element, { label, key }: Wanted): { box: HTMLElement; field: HTMLElement | null } | null {
  const first = (selector: string, is: (el: HTMLElement) => boolean) => [...root.querySelectorAll<HTMLElement>(selector)].find((x) => seen(x) && is(x));
  const name = key ? first('[data-option]', (x) => x.dataset.option === key) : first(NAMES, (x) => words(x) === label);
  if (name) {
    const box = name.closest<HTMLElement>(BOXES) ?? name;
    return { box, field: box.querySelector<HTMLElement>(FIELDS) };
  }
  if (key) return null;
  // Without a label of its own, a field has it for screen readers only; a button is what it says.
  const own = first('[aria-label]', (x) => x.getAttribute('aria-label') === label) ?? first('button', (x) => words(x) === label);
  return own ? { box: own, field: own.matches('input, textarea, button') ? own : own.querySelector<HTMLElement>(FIELDS) } : null;
}

/**
 * Scrolls to an option, puts the cursor in it and marks it for a moment. What the page still loads is
 * waited for; without the option (a list may be empty) the page or tab simply stays open.
 */
export function showOption(root: () => Element | null, wanted: Wanted): () => void {
  let timer = 0;
  const stop = () => {
    seenChange.disconnect();
    window.clearTimeout(timer);
    for (const on of ['pointerdown', 'keydown']) window.removeEventListener(on, stop, true);
  };
  const look = () => {
    const at = root();
    const hit = at && find(at, wanted);
    if (!hit) return;
    stop();
    hit.box.scrollIntoView({ block: 'center' });
    hit.box.setAttribute('data-found', '');
    window.setTimeout(() => hit.box.removeAttribute('data-found'), 2500);
    // Windows that open or close move the focus first. By touch, the keyboard would cover what was looked for.
    if (matchMedia('(pointer: fine)').matches) window.setTimeout(() => { if (hit.field?.isConnected) hit.field.focus({ preventScroll: true }); }, 350);
  };
  const seenChange = new MutationObserver(look);
  // Whoever goes on working in the meantime isn't pulled away.
  for (const on of ['pointerdown', 'keydown']) window.addEventListener(on, stop, true);
  timer = window.setTimeout(stop, 8000);
  seenChange.observe(document.body, { childList: true, subtree: true });
  look();
  return stop;
}
