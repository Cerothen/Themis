/**
 * The sound of a live view comes as messages that begin with SND1. Behind that stand the samples per
 * second (4 bytes, lowest first) and the samples: one channel, 16 bits, lowest byte first. A message
 * without samples says that sound is on, but nothing plays.
 */
const MARK = [0x53, 0x4e, 0x44, 0x31];
const HEAD = 8;

export interface LiveSound { rate: number; samples: Float32Array<ArrayBuffer> }

/** Null for anything else, such as a picture. */
export function readSound(message: ArrayBuffer): LiveSound | null {
  const v = new DataView(message);
  if (v.byteLength < HEAD || MARK.some((b, i) => v.getUint8(i) !== b)) return null;
  const rate = v.getUint32(4, true);
  const samples = new Float32Array(Math.floor((v.byteLength - HEAD) / 2));
  for (let i = 0; i < samples.length; i++) samples[i] = v.getInt16(HEAD + 2 * i, true) / 0x8000;
  return { rate, samples };
}

/** Sound starts this late, in seconds, so that a message that is held up a little leaves no gap. */
const AHEAD = 0.2;
/** What would play later than this is left out, or the sound would lag behind the picture ever more. */
const LATEST = 0.8;

/** When the next piece begins: right after the last one, a little later after a gap, or null to leave it out. */
export function begins(now: number, end: number): number | null {
  if (end < now) return now + AHEAD;
  return end - now > LATEST ? null : end;
}

/** Plays the pieces one after the other. Make it while handling a click, or the browser keeps it silent. */
export class SoundPlayer {
  private readonly ctx = new AudioContext();
  private end = 0;

  play({ rate, samples }: LiveSound) {
    if (!samples.length || rate < 8000 || rate > 96000 || this.ctx.state === 'closed') return;
    const at = begins(this.ctx.currentTime, this.end);
    if (at === null) return;
    const buffer = this.ctx.createBuffer(1, samples.length, rate);
    buffer.copyToChannel(samples, 0);
    const source = this.ctx.createBufferSource();
    source.buffer = buffer;
    source.connect(this.ctx.destination);
    source.start(at);
    this.end = at + buffer.duration;
  }

  close() { void this.ctx.close().catch(() => {}); }
}
