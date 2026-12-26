/**
 * The pictures of a live view. The first is a whole one; later messages begin with TIL1 and hold only
 * the tiles that changed. The format is described in docs/spec/api.md, "Pictures in parts".
 */
const MARK = [0x54, 0x49, 0x4c, 0x31];
const HEAD = 16;
/** The side of a tile, and of the place it has in a JPEG, where a little of what is around it goes along. */
const STEP = 60;
const CELL = 64;
/** How many tiles stand in a row of a JPEG at most. */
const ROW = 16;

/** Some tiles by their numbers and the JPEG that holds them; without tiles that is a whole picture. */
export interface LivePart { tiles: number[]; jpeg: Uint8Array<ArrayBuffer> }
export interface LiveTiles { w: number; h: number; parts: LivePart[] }

/** Null for anything else, such as a whole picture. Throws when the message is cut off. */
export function readTiles(message: ArrayBuffer): LiveTiles | null {
  const v = new DataView(message);
  if (v.byteLength < HEAD || MARK.some((b, i) => v.getUint8(i) !== b)) return null;
  const parts: LivePart[] = [];
  let at = HEAD;
  while (at < v.byteLength) {
    const n = v.getUint16(at, true);
    const tiles = Array.from({ length: n }, (_, i) => v.getUint16(at + 2 + 2 * i, true));
    at += 2 + 2 * n;
    const size = v.getUint32(at, true);
    parts.push({ tiles, jpeg: new Uint8Array(message, at + 4, size) });
    at += 4 + size;
  }
  return { w: v.getUint16(12, true), h: v.getUint16(14, true), parts };
}

/** Where a tile goes on a picture of w x h, and where it stands in the JPEG as number i. */
export function place(tile: number, i: number, w: number, h: number) {
  const across = Math.ceil(w / STEP);
  const x = (tile % across) * STEP;
  const y = Math.floor(tile / across) * STEP;
  const inside = (p: number, side: number) => p - Math.min(Math.max(p - (CELL - STEP) / 2, 0), side - CELL);
  return {
    x, y, w: Math.min(STEP, w - x), h: Math.min(STEP, h - y),
    fromX: (i % ROW) * CELL + inside(x, w), fromY: Math.floor(i / ROW) * CELL + inside(y, h),
  };
}

/** Puts the pictures together on a canvas. */
export class LivePainter {
  readonly canvas = document.createElement('canvas');
  private readonly on = this.canvas.getContext('2d', { alpha: false })!;
  private begun = false;

  /**
   * Shows a message only once all of it is readable, so that a broken one never spoils the picture
   * before. Throws then, and also when there is no picture that its parts belong to; only a whole one
   * helps after that.
   */
  async show(message: ArrayBuffer) {
    const { w, h, parts } = readTiles(message) ?? { w: 0, h: 0, parts: [{ tiles: [], jpeg: new Uint8Array(message) }] };
    const read = await Promise.allSettled(parts.map((p) => createImageBitmap(new Blob([p.jpeg]))));
    const images = read.flatMap((r) => (r.status === 'fulfilled' ? [r.value] : []));
    try {
      if (images.length < parts.length) throw new Error('unreadable picture');
      if (parts[0]?.tiles.length !== 0 && !(this.begun && w === this.canvas.width && h === this.canvas.height)) throw new Error('no picture to change');
      parts.forEach((p, n) => {
        const image = images[n]!;
        if (p.tiles.length) {
          p.tiles.forEach((tile, i) => {
            const t = place(tile, i, w, h);
            this.on.drawImage(image, t.fromX, t.fromY, t.w, t.h, t.x, t.y, t.w, t.h);
          });
          return;
        }
        // Setting the size clears the canvas, which would flicker.
        if (this.canvas.width !== image.width || this.canvas.height !== image.height) Object.assign(this.canvas, { width: image.width, height: image.height });
        this.on.drawImage(image, 0, 0);
        this.begun = true;
      });
    } finally {
      images.forEach((i) => i.close());
    }
  }
}
