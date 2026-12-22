/** Operator and function keys for a grade; digits, clear and = are always there. */
export function calculatorKeys(n: number): string[] {
  if (n < 1) return [];
  if (n <= 3) return ['+', '−'];
  if (n <= 5) return ['+', '−', '×', '÷'];
  if (n === 6) return ['+', '−', '×', '÷', '.', '%'];
  return ['+', '−', '×', '÷', '.', '%', '(', ')', '²', '√', 'π'];
}

/** Works out what was typed with those keys; null when it isn't complete or divides by zero. */
export function calculate(expr: string): number | null {
  let i = 0;
  const fail = (): never => { throw new Error('incomplete'); };
  const sum = (): number => {
    let v = product();
    for (;;) {
      if (expr[i] === '+') { i++; v += product(); } else if (expr[i] === '−') { i++; v -= product(); } else return v;
    }
  };
  const product = (): number => {
    let v = postfix();
    for (;;) {
      if (expr[i] === '×') { i++; v *= postfix(); } else if (expr[i] === '÷') { i++; v /= postfix() || fail(); } else return v;
    }
  };
  const postfix = (): number => {
    let v = unary();
    for (;;) {
      if (expr[i] === '²') { i++; v *= v; } else if (expr[i] === '%') { i++; v /= 100; } else return v;
    }
  };
  const unary = (): number => {
    if (expr[i] === '−') { i++; return -unary(); }
    if (expr[i] === '√') { i++; const v = unary(); return v < 0 ? fail() : Math.sqrt(v); }
    if (expr[i] === '(') { i++; const v = sum(); if (expr[i] !== ')') fail(); i++; return v; }
    if (expr[i] === 'π') { i++; return Math.PI; }
    const digits = /^(\d+\.?\d*|\.\d+)/.exec(expr.slice(i))?.[0] ?? fail();
    i += digits.length;
    return Number(digits);
  };
  try {
    const v = sum();
    return i === expr.length && Number.isFinite(v) ? v : null;
  } catch {
    return null;
  }
}

/** Whole numbers without ".0", others with at most 8 places. */
export const formatNumber = (v: number) => String(Number(v.toFixed(8))).replace('-', '−');
