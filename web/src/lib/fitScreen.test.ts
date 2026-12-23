import { expect, test } from 'vitest';
import { BAR, fitScreen } from './fitScreen';

test('the bar goes where it costs the picture least, and the picture keeps its shape', () => {
  // A tablet held upright leaves room at the sides.
  expect(fitScreen(1600, 900, 800, 1280)).toEqual({ bar: 'side', w: 562, h: 900 });
  // Held sideways in a window of about its own shape, the bar goes below.
  expect(fitScreen(1440, 900 + BAR, 1280, 800)).toEqual({ bar: 'bottom', w: 1440, h: 900 });
  // A window wider than the picture has room beside it.
  expect(fitScreen(1900, 900, 1280, 800)).toEqual({ bar: 'side', w: 1440, h: 900 });
  // A phone held upright that shows a wide screen.
  expect(fitScreen(400, 800, 1280, 800)).toEqual({ bar: 'bottom', w: 400, h: 250 });
  expect(fitScreen(1000, 600, 0, 0).w).toBe(0);
});
