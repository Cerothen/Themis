import { useState } from 'preact/hooks';
import { Brand, Logo, Stage, Waiting } from './brand.tsx';
import { BankLines, clock, key, say, send, Sheet, Slider, span, t, tellApp, useSend, type Admin, type View } from './kit.tsx';
import { Secret } from './signin.tsx';

const WHY: Record<string, string> = {
  no_child: 'why_no_child', outside_windows: 'why_outside', no_access: 'why_no_access', time_up: 'why_time_up', daily_limit: 'why_daily',
  always_blocked: 'why_blocked', app_limit: 'why_app_limit', not_in_account: 'why_not_in_account',
};
export const why = (reason: string) => say(WHY[reason] ?? reason);

export function Ask({ ask, onDone }: { ask: NonNullable<View['ask']>; onDone: () => void }) {
  const [minutes, setMinutes] = useState(Math.min(15, ask.max)), [reason, setReason] = useState('');
  const { go, busy, problem } = useSend();
  if (ask.pending) return <p>{t('ask_waiting', ask.pending)}</p>;
  return (
    <form onSubmit={(e) => { e.preventDefault(); void go('ask', { minutes, reason }).then((ok) => ok && onDone()); }}>
      <Slider value={minutes} min={ask.step} max={ask.max} step={ask.step} onChange={setMinutes} label={t('minutes', minutes)} />
      <input maxLength={500} placeholder={t('ask_why')} aria-label={t('ask_why')} value={reason} onInput={(e) => setReason(e.currentTarget.value)} />
      <p class="problem">{problem}</p>
      <button class="main" disabled={busy}>{t('ask_parent')}</button>
    </form>
  );
}

/** Take time out of the bank for this window, or put back what isn't used yet. */
export function Bank({ bank, onDone }: { bank: NonNullable<View['bank']>; onDone: () => void }) {
  const { go, busy, problem } = useSend();
  const change = (seconds: number) => void go('bank', { seconds }).then((ok) => ok && onDone());
  return (
    <div>
      <BankLines bank={bank} />
      {!bank.usable ? <p>{t('bank_not_now')}</p> : (
        <>
          <section>
            <h2>{t('use_bank')}</h2>
            {bank.seconds <= 0 ? <p>{t('bank_empty')}</p> : <><Minutes most={bank.seconds} busy={busy} action={t('use_it')} main onDone={change} /><p class="hint">{t('bank_hint')}</p></>}
          </section>
          {bank.planned > 0 && (
            <section>
              <h2>{t('bank_return')}</h2>
              <Minutes most={bank.planned} busy={busy} action={t('bank_return_it')} onDone={(n) => change(-n)} />
              <p class="hint">{t('bank_return_hint')}</p>
            </section>
          )}
          <p class="problem">{problem}</p>
        </>
      )}
    </div>
  );
}

/** Whole minutes up to a number of seconds; the last one may be a part of a minute. */
function Minutes({ most, busy, action, main, onDone }: { most: number; busy: boolean; action: string; main?: boolean; onDone: (seconds: number) => void }) {
  const top = Math.ceil(most / 60), [at, setAt] = useState(Infinity), minutes = Math.min(at, top);
  return (
    <>
      <Slider value={minutes} min={0} max={top} step={1} onChange={setAt} label={t('minutes', minutes)} />
      <button class={main ? 'main' : ''} disabled={busy || !minutes} onClick={() => onDone(Math.min(minutes * 60, most))}>{action}</button>
    </>
  );
}

const CHORE: Record<string, string> = { pending: 'chore_pending', approved: 'chore_approved', denied: 'chore_denied' };
export function Chores({ chores }: { chores: NonNullable<View['chores']> }) {
  return (
    <ul class="list">
      {chores.map((c) => (
        <li key={c.id}>
          <span><b>{c.name}</b>{c.reward > 0 && <small>{t('reward', span(c.reward))}</small>}</span>
          {CHORE[c.status] && <small class={c.status}>{say(CHORE[c.status])}</small>}
          {c.status !== 'pending' && c.status !== 'approved' && <button onClick={() => void send('chore', { id: c.id })}>{t('chore_done')}</button>}
        </li>
      ))}
    </ul>
  );
}

export function Games({ games }: { games: NonNullable<View['games']> }) {
  const [picked, setPicked] = useState('');
  const g = games.find((x) => x.key === picked);
  return (
    <>
      <div class="games">{games.map((x) => <button key={x.key} onClick={() => setPicked(x.key)}><GamePicture g={x} /><span>{x.name}</span></button>)}</div>
      {g && (
        <Sheet title={g.name} onClose={() => setPicked('')}>
          <div class="picked"><GamePicture g={g} /></div>
          <p>{t('pick_grade')}</p>
          <div class="grades">{g.grades.map((x) => <button key={x} class={x === g.own ? 'own' : ''} aria-label={x === g.own ? `${x}, ${t('your_grade')}` : x} onClick={() => void send('play', { key: g.key, grade: x, ...room() })}>{x}</button>)}</div>
        </Sheet>
      )}
    </>
  );
}
/** The first letter of its name stands in for a picture that is missing. */
const GamePicture = ({ g }: { g: NonNullable<View['games']>[number] }) => (g.picture ? <img src={`/api/avatar/${g.picture}?k=${key}`} alt="" /> : <i aria-hidden="true">{g.name.slice(0, 1).toUpperCase()}</i>);
/** What a game gets to draw on. */
export const room = () => ({ width: window.innerWidth, height: window.innerHeight - 56 });

const DATA: [string, string, string][] = [
  ['usage', 'data_usage', 'usage'], ['web', 'data_web', 'web_history'], ['dns', 'data_dns', 'dns_lookups'], ['games', 'data_games', 'game_sessions'],
  ['screenshots', 'data_screenshots', 'screenshots'], ['files', 'data_files', 'file_transfers'],
];
export function Privacy({ privacy }: { privacy: NonNullable<View['privacy']> }) {
  return (
    <div>
      <p>{t('privacy_text')}</p>
      <h2>{t('privacy_kept')}</h2>
      <ul class="list">
        {DATA.map(([id, text, kept]) => {
          const days = privacy.retention[kept] ?? 0;
          return <li key={id}><span>{say(text)}</span><small>{!privacy.collects[id] ? t('not_collected') : days ? t('kept_days', days) : t('kept_forever')}</small></li>;
        })}
      </ul>
      <h2>{t('privacy_live')}</h2>
      <p>{t('privacy_live_text')}</p>
    </div>
  );
}

// --- For parents -----------------------------------------------------------------------------------

function Confirm({ text, label, run }: { text: string; label: string; run: () => void }) {
  const [ask, setAsk] = useState(false);
  if (!ask) return <button class="danger" onClick={() => setAsk(true)}>{label}</button>;
  return <div class="confirm"><p>{text}</p><div class="row"><button onClick={() => setAsk(false)}>{t('cancel')}</button><button class="danger" onClick={run}>{label}</button></div></div>;
}

export function Address({ old }: { old: string }) {
  const [url, setUrl] = useState(old), [ok, setOk] = useState(false);
  const { go, busy, problem } = useSend();
  return (
    <form onSubmit={(e) => { e.preventDefault(); setOk(false); void go('admin/address', { url }).then((r) => setOk(!!r)); }}>
      <p>{t('reconnect_text')}</p>
      <input type="url" aria-label={t('server_address')} value={url} onInput={(e) => setUrl(e.currentTarget.value)} />
      <p class="problem" role="alert">{problem}</p>
      <button disabled={busy}>{ok ? t('done') : t('reconnect')}</button>
    </form>
  );
}

export function PinGate({ onClose }: { onClose: () => void }) {
  const { go, busy, problem } = useSend();
  return <Sheet title={t('admin')} onClose={onClose}><div class="center"><p>{t('pin_text')}</p><Secret kind="pin" busy={busy} onDone={(secret) => void go('admin/open', { secret })} /><p class="problem" role="alert">{problem}</p></div></Sheet>;
}

export function AdminPage({ v, admin, onClose }: { v: View; admin: Admin; onClose: () => void }) {
  const [mode, setMode] = useState('unlimited'), [minutes, setMinutes] = useState(60), [limit, setLimit] = useState(30), [earn, setEarn] = useState(false), [bank, setBank] = useState(false);
  const [licences, setLicences] = useState('');
  const { go, busy, problem } = useSend();
  const close = () => { void send('admin/close'); onClose(); };
  const num = (value: number, set: (n: number) => void, label: string) => <label>{label}<input type="number" min={1} max={1440} value={value} onInput={(e) => set(Number(e.currentTarget.value))} /></label>;
  return (
    <Sheet title={t('admin_info')} onClose={close}>
      <p class="problem" role="alert">{problem}</p>
      <section>
        <h2>{t('pause_title')}</h2>
        {admin.paused ? (
          <div class="row"><span>{t('paused')} · {t('until', clock(admin.paused))}</span><button class="main" disabled={busy} onClick={() => void go('admin/resume')}>{t('rules_on')}</button></div>
        ) : (
          <div class="row wrap"><span>{t('pause_all')}</span>{[15, 60, 180].map((n) => <button key={n} disabled={busy} onClick={() => void go('admin/pause', { minutes: n })}>{span(n * 60)}</button>)}<button disabled={busy} onClick={() => void go('admin/pause', { minutes: 0 })}>{t('until_tomorrow')}</button></div>
        )}
      </section>
      {v.child && (
        <section>
          <h2>{t('temp_title', v.child.name)}</h2>
          <div class="row wrap">{[['unlimited', t('mode_unlimited')], ['time_limited', t('mode_limited')], ['no_access', t('mode_none')]].map(([m, name]) => <button key={m} class={m === mode ? 'main' : ''} onClick={() => setMode(m)}>{name}</button>)}</div>
          <div class="row wrap">
            {num(minutes, setMinutes, t('temp_for'))}
            {mode === 'time_limited' && num(limit, setLimit, t('temp_limit'))}
            {mode !== 'unlimited' && <label><input type="checkbox" checked={earn} onChange={(e) => setEarn(e.currentTarget.checked)} />{t('temp_earn')}</label>}
            {mode === 'time_limited' && <label><input type="checkbox" checked={bank} onChange={(e) => setBank(e.currentTarget.checked)} />{t('temp_bank')}</label>}
            <button class="main" disabled={busy || !minutes} onClick={() => void go('admin/window', { mode, minutes, limit, earn: earn && mode !== 'unlimited', bank: bank && mode === 'time_limited' })}>{t('start_now')}</button>
          </div>
        </section>
      )}
      {v.os === 'ios' && <section><h2>{t('choose_apps')}</h2><p>{t('choose_apps_text')}</p><button class="main" onClick={() => tellApp('setup')}>{t('choose_apps')}</button></section>}
      <section>
        <h2>{t('status_title')}</h2>
        <ul class="list">
          {([[t('server'), admin.server], [t('last_contact'), admin.contact ? new Date(admin.contact).toLocaleString() : t('never')], [t('rules_now'), [v.child?.name, admin.window].filter(Boolean).join(' · ') || '–'],
            [t('waiting_up'), admin.waiting], [t('device_id'), admin.deviceId], [t('app_version'), v.version + (v.debug ? ' (debug)' : '')]] as [string, string | number][]).map(([k, x]) => <li key={k}><span>{k}</span><small>{x}</small></li>)}
          {admin.filter && <li><span>{t('filter_problem')}</span><small>{admin.filter}</small></li>}
          {(admin.problems ?? []).map((p) => <li key={p.feature}><span>{p.feature}</span><small>{p.reason}</small></li>)}
        </ul>
        <button disabled={busy} onClick={() => void go('admin/sync')}>{t('sync_now')}</button>
        {licences ? <pre class="licences">{licences}</pre> : <button class="quiet" onClick={() => void fetch('licenses.txt').then((r) => r.text()).then(setLicences)}>{t('licenses')}</button>}
      </section>
      <section><h2>{t('change_address')}</h2><Address old={admin.server} /></section>
      <section><h2>{t('offboard')}</h2><Confirm text={t('offboard_admin_q')} label={t('offboard')} run={() => void go('admin/remove')} /></section>
    </Sheet>
  );
}

/** The server stayed away for longer than the parents allow. */
export function Lockout({ v, onAdmin }: { v: View; onAdmin: () => void }) {
  const { go, problem } = useSend(), locked = v.lockout === 'locked';
  return (
    <Stage>
      <Logo size={64} />
      <h1>{t('lockout_title')}</h1>
      <p>{locked ? t('lockout_locked') : t('lockout_released')}</p>
      <Address old="" />
      <p class="problem" role="alert">{problem}</p>
      {locked ? <Confirm text={t('erase_q')} label={t('erase')} run={() => void go('admin/erase')} /> : <Confirm text={t('offboard_q')} label={t('offboard')} run={() => void go('admin/remove')} />}
      {/* The PIN is kept on the computer, so it works however long the server has been away. */}
      <button onClick={onAdmin}>{t('admin')}</button>
    </Stage>
  );
}

/** Before the computer belongs to a server. */
export function Setup({ v }: { v: View }) {
  const [server, setServer] = useState(''), [token, setToken] = useState(''), [ca, setCa] = useState(''), [anyCert, setAny] = useState(false);
  const { go, busy, problem } = useSend();
  if (v.link === 'connecting') return <Stage center><Waiting>{t('connecting')}</Waiting></Stage>;
  const field = (label: string, value: string, set: (s: string) => void, more = {}) => <label>{label}<input value={value} onInput={(e) => set(e.currentTarget.value)} spellcheck={false} autocomplete="off" {...more} /></label>;
  return (
    <Stage>
      <Brand />
      <h1>{t('setup_title')}</h1>
      <p>{t('setup_text')}</p>
      <form onSubmit={(e) => { e.preventDefault(); void go('setup', { setup: { server, token, ca, anyCert: anyCert && ca !== '' } }); }}>
        {field(t('server_address'), server, setServer, { placeholder: 'https://', autoFocus: true })}
        {field(t('setup_code'), token, setToken)}
        {field(t('setup_ca'), ca, setCa)}
        {ca ? <label class="check"><input type="checkbox" checked={anyCert} onChange={(e) => setAny(e.currentTarget.checked)} />{t('setup_any_cert')}</label> : <p class="hint">{t('setup_no_ca')}</p>}
        <p class="problem" role="alert">{problem || (v.link === 'unreachable' ? t('setup_unreachable') : v.link === 'untrusted' ? t('setup_failed', t('setup_untrusted')) : v.link === 'rejected' ? t('setup_refused') : '')}</p>
        <button class="main" disabled={busy || !server || !token}>{t('connect')}</button>
      </form>
    </Stage>
  );
}
