import { render } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { Brand, Scene, Stage, Waiting, wear } from './brand.tsx';
import { Avatar, BankLines, Card, clock, closeWindow, follow, key, loadTexts, Piggy, send, Sheet, span, speakIn, t, wanted, type View } from './kit.tsx';
import { AdminPage, Ask, Bank, Chores, Games, Lockout, PinGate, Privacy, room, Setup, why } from './pages.tsx';
import { Play } from './play.tsx';
import { MySignIn, Who } from './signin.tsx';

const LINK: Record<string, () => string> = { unreachable: () => t('needs_server'), untrusted: () => t('untrusted_text'), pending: () => t('link_pending'), rejected: () => t('link_rejected') };

function Home({ v, open }: { v: View; open: (page: string) => void }) {
  const d = v.day, kid = v.child!, locked = v.cover !== '' || !!d?.reason;
  const banked = !locked && !d?.paused && d?.remaining != null ? v.bank?.left ?? 0 : 0;
  const usedMax = Math.max(1, ...(d?.apps ?? []).map((a) => a.seconds));
  return (
    <main>
      <Card class={`time ${locked ? 'locked' : ''}`}>
        <h1>{d?.paused ? t('paused') : locked ? why(d?.reason || v.cover) : d?.remaining == null ? t('no_limit_now') : span(d.remaining)}{banked > 0 && <Piggy />}</h1>
        {!locked && !d?.paused && d?.remaining != null && <p>{t('time_left')}{banked > 0 && ` · ${t('from_bank', span(banked))}`}</p>}
        {d?.until && !d.paused && <p>{locked ? t('changes_at', clock(d.until)) : t('until', clock(d.until))}</p>}
        {locked && d?.rule && <p class="hint">{t('why_rule', d.rule)}</p>}
        {v.cover && <p class="hint">{t('programs_wait')}</p>}
        {v.bank && <BankLines bank={v.bank} />}
        <div class="row wrap">
          {v.earn && <button class="main" onClick={() => void send('play', room())}>{t('earn_time')}</button>}
          {v.bank?.usable && v.bank.seconds > 0 && <button onClick={() => open('bank')}>{t('use_bank')}</button>}
          {v.bank?.usable && v.bank.planned > 0 && <button onClick={() => open('bank')}>{t('bank_return')}</button>}
          {v.ask && <button onClick={() => open('ask')}>{t('ask_time')}</button>}
        </div>
        {!!v.ask?.pending && <p class="hint">{t('ask_waiting', v.ask.pending)}</p>}
      </Card>
      {v.cover && !!v.open?.length && <Card title={t('still_open')}><div class="tiles apps">{v.open.map((a) => <button key={a.id} onClick={() => void send('launch', { id: a.id })}><img src={`/api/icon/${encodeURIComponent(a.id)}?k=${key}`} alt="" onError={(e) => { e.currentTarget.style.visibility = 'hidden'; }} />{a.label}</button>)}</div></Card>}
      {!!v.chores?.length && <Card title={t('chores')}><Chores chores={v.chores} /></Card>}
      {d && (
        <Card title={t('used_today')}>
          <p class="big">{span(d.used)}</p>
          {(d.devices?.length ?? 0) > 1 && <ul class="list">{d.devices!.map((x) => <li key={x.id}><span>{x.id ? x.label : t('this_device')}</span><small>{span(x.seconds)}</small></li>)}</ul>}
          <ul class="bars">{(d.apps ?? []).map((a) => <li key={a.id}><span>{a.label}</span><i style={{ width: `${(a.seconds / usedMax) * 100}%` }} /><small>{span(a.seconds)}</small></li>)}</ul>
          {d.earned > 0 && <p>{t('earned_today')}: {span(d.earned)}</p>}
          {d.bonus > 0 && <p>{t('bonus_today')}: {span(d.bonus)}</p>}
        </Card>
      )}
      {!!v.games?.length && !locked && <Card class="wide" title={t('free_games')}><p class="hint">{t('free_games_text')}</p><Games games={v.games} /></Card>}
      <nav>
        <button class="quiet" onClick={() => open('privacy')}>{t('privacy')}</button>
        {v.canChangeSignIn && <button class="quiet" onClick={() => open('signin')}>{t('my_sign_in')}</button>}
        {(v.children?.length ?? 0) > 1 && <button class="quiet" onClick={() => open('who')}>{t('switch_child')} ({kid.name})</button>}
      </nav>
    </main>
  );
}

function App() {
  const [v, setV] = useState<View | null>(null), [page, setPage] = useState(wanted()), [covered, setCovered] = useState(false);
  useEffect(() => {
    void loadTexts().catch(() => {}).then(() => follow((x) => { if (x) { speakIn(x.lang, x.os); wear(x.brand); } setV(x); }));
    const turn = () => setPage(wanted()); // the agent opens a page in a window that is already there
    window.addEventListener('hashchange', turn);
    // While the screen is covered nothing may be dropped on or saved from the page.
    const no = (e: Event) => e.preventDefault();
    for (const x of ['contextmenu', 'dragover', 'drop']) window.addEventListener(x, no);
    return () => window.removeEventListener('hashchange', turn);
  }, []);
  // A sheet that was open belongs to the page before the screen was covered, not to the cover.
  useEffect(() => { if (!!v?.cover !== covered) { setCovered(!!v?.cover); if (v?.cover) setPage('home'); } }, [v?.cover]);
  useEffect(() => { document.title = v?.child ? t('hi', v.child.name) : v?.brand?.name || ' '; }, [v?.child?.name, v?.brand?.name, v?.lang]);
  if (!v || v.away) return <main class="narrow center"><Waiting>{t('one_moment')}</Waiting></main>;
  const home = () => setPage('home');
  if (!v.enrolled) return <Setup v={v} />;
  const leave = v.os !== 'ios' && (
    <>
      <button onClick={() => void send('lock')}>{t('lock')}</button>
      <button onClick={() => void send('signout')}>{t('sign_out')}</button>
    </>
  );
  const dismiss = () => { void send('dismiss'); home(); if (!v.cover) closeWindow(); };
  const over = (
    <>
      {page === 'admin' && (v.admin ? <AdminPage v={v} admin={v.admin} onClose={home} /> : <PinGate onClose={home} />)}
      {v.message && <Sheet title={v.message.title} onClose={dismiss}><p class="big">{v.message.body}</p><button class="main" onClick={dismiss}>{t('ok')}</button></Sheet>}
      {!v.message && v.blocked && (
        <Sheet title={t('closed_title', v.blocked.label)} onClose={dismiss}>
          <p>{why(v.blocked.reason)}</p>
          {v.blocked.rule && <p class="hint">{t('why_rule', v.blocked.rule)}</p>}
          <div class="row">{v.askApps && <AskApp />}<button class="main" onClick={dismiss}>{t('ok')}</button></div>
        </Sheet>
      )}
    </>
  );
  if (v.lockout) return <><Lockout v={v} onAdmin={() => setPage('admin')} />{over}</>;
  if (v.play) return <><Play play={v.play} />{over}</>;
  const who = !v.child && !v.exempt && (v.children?.length ?? 0) > 0;
  return (
    <div class={v.cover ? 'covered' : ''}>
      {v.cover && v.child && <Scene />}
      <header class="top">
        <button class="quiet" onClick={() => setPage('admin')}>{t('admin')}</button>
        <Brand />
        <span class="space" />
        {v.child && <><b>{t('hi', v.child.name)}</b><Avatar kid={v.child} size={40} /></>}
        {v.cover && leave}
      </header>
      {v.sharing && <p class="note">{v.sharing === 'control' ? t('live_control_text') : t('live_view_text')}</p>}
      {LINK[v.link] && <p class="note">{LINK[v.link]()}</p>}
      {v.child ? <Home v={v} open={setPage} /> : who ? <Stage><h1>{t('who_uses')}</h1><Who kids={v.children!} /></Stage>
        : <Stage center>{!v.rules ? <Waiting>{t('waiting_for_rules')}</Waiting> : <p class="big">{v.exempt ? t('exempt') : t('no_child_here')}</p>}</Stage>}
      {v.child && page === 'who' && <Sheet title={t('who_uses')} onClose={home}><Who kids={v.children!} onDone={home} /></Sheet>}
      {v.child && page === 'signin' && <Sheet title={t('my_sign_in')} onClose={home}><MySignIn kid={v.child} onDone={home} /></Sheet>}
      {v.ask && page === 'ask' && <Sheet title={t('ask_time')} onClose={home}><Ask ask={v.ask} onDone={home} /></Sheet>}
      {v.child && v.bank && page === 'bank' && <Sheet title={t('dock_bank')} onClose={home}><Bank bank={v.bank} onDone={home} /></Sheet>}
      {v.privacy && page === 'privacy' && <Sheet title={t('privacy')} onClose={home}><Privacy privacy={v.privacy} /></Sheet>}
      {over}
    </div>
  );
}

function AskApp() {
  const [asked, setAsked] = useState(false);
  return asked ? <span>{t('asked')}</span> : <button onClick={() => void send('askapp').then((r) => setAsked(!r.error))}>{t('ask_app')}</button>;
}

render(<App />, document.getElementById('app')!);
