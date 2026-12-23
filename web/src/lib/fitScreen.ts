/** How thick the bar with the buttons is. */
export const BAR = 48;

/**
 * The largest picture of w by h that fits a window beside its bar of buttons, and where the bar
 * takes the least of it: beside a tall picture, and beside a wide one that leaves room there
 * anyway, otherwise below.
 */
export function fitScreen(width: number, height: number, w: number, h: number): { bar: 'side' | 'bottom'; w: number; h: number } {
  const wide = width >= height;
  if (!w || !h) return { bar: wide ? 'side' : 'bottom', w: 0, h: 0 };
  const side = Math.min((width - BAR) / w, height / h);
  const bottom = Math.min(width / w, (height - BAR) / h);
  const scale = Math.max(0, side, bottom);
  return { bar: side >= bottom ? 'side' : 'bottom', w: Math.floor(w * scale), h: Math.floor(h * scale) };
}
