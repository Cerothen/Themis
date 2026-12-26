export function toBase64(b: Uint8Array): string {
  let s = '';
  for (const c of b) s += String.fromCharCode(c);
  return btoa(s);
}

export const fromBase64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

/** Typing for a shell that has no terminal of its own: it only takes whole lines and shows none of them. */
export class LineEditor {
  private line: string[] = [];
  private history: string[] = [];
  private at = 0;

  /** What to show for some input, and what to send when a line is complete. */
  type(input: string): { echo: string; send: string } {
    let echo = '', send = '';
    const replace = (text: string) => {
      echo += '\b \b'.repeat(this.line.length) + text;
      this.line = [...text];
    };
    if (input === '\x1b[A' || input === '\x1b[B') {
      this.at = Math.min(this.history.length, Math.max(0, this.at + (input === '\x1b[A' ? -1 : 1)));
      replace(this.history[this.at] ?? '');
      return { echo, send };
    }
    if (input.startsWith('\x1b')) return { echo, send }; // other keys that move about
    for (const c of input.replace(/\r\n/g, '\r')) {
      if (c === '\r' || c === '\n') {
        const line = this.line.join('');
        if (line.trim()) this.history.push(line);
        this.at = this.history.length;
        this.line = [];
        echo += '\r\n';
        send += `${line}\n`;
      } else if (c === '\x7f' || c === '\b') {
        if (this.line.pop() !== undefined) echo += '\b \b';
      } else if (c === '\x03' || c === '\x18') {
        // Nothing in such a shell could read Ctrl+X, so it stops what runs too.
        this.line = [];
        echo += c === '\x03' ? '^C\r\n' : '^X\r\n';
        send += '\x03\n'; // the device makes a signal of it; the shell answers with a new prompt
      } else if (c === '\t' || c >= ' ') {
        const shown = c === '\t' ? ' ' : c;
        this.line.push(shown);
        echo += shown;
      }
    }
    return { echo, send };
  }
}
