<script lang="ts">
  // One person's few seconds at the clock: their PIN, how their day stands,
  // and one big button that is most likely right. Then it goes back by itself.
  import { onMount } from "svelte";
  import type { Fault } from "@cell/app/api";
  import Avatar from "@cell/app/Avatar.svelte";
  import { t } from "@cell/app/words";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import DayBar, { axis } from "../parts/DayBar.svelte";
  import { account, add, clock as hm, dayName, hours, iso } from "../words.ts";
  import { clock, type Day, type Face, type Press } from "./clock.svelte.ts";
  import Pad from "./Pad.svelte";
  let { who, onclose }: { who: Face; onclose: () => void } = $props();
  // svelte-ignore state_referenced_locally
  let step = $state<"pin" | "birthday" | "code" | "new" | "again" | "day" | "said">(who.how);
  let pin = "", proof = "", picked = "";
  let day = $state.raw<Day>(), busy = $state(false), fault = $state.raw<{ what: string; next: string }>(), wrong = $state(0), forgotten = $state(false);
  let said = $state.raw<{ title: string; text: string; work?: Day["work"]; away?: boolean }>();
  let to = $state(0), later = $state(false), ended = $state(false);
  const misfit = $derived(clock.misfits.find((m) => m.person === who.id));

  // Back to everyone when nobody touches it any more, sooner once all is said.
  let idle: ReturnType<typeof setTimeout>, touched = $state(0);
  $effect(() => {
    void touched;
    const ms = step === "said" ? 6000 : 30000;
    idle = setTimeout(onclose, ms);
    return () => clearTimeout(idle);
  });
  onMount(async () => {
    if (who.how === "pin") return;
    await clock.refresh(); // a code may have come since
    const now = clock.page?.people.find((p) => p.id === who.id);
    if (now && step === who.how) step = now.how;
  });

  const say = (e: unknown) => {
    const f = e as Fault;
    wrong++;
    fault = { what: f.message, next: f.next || f.detail || "" };
    return f;
  };
  async function run(f: () => Promise<void>) {
    busy = true;
    fault = undefined;
    try {
      await f();
    } catch (e) {
      const x = say(e);
      if (x.code === "needs-code") step = "code";
      else if (x.code === "has-pin") step = "pin";
      else if (x.code === "easy-pin") step = "new";
      else if (x.code === "wrong" && step !== "pin" && step !== "day") step = "code" === who.how || step === "code" ? "code" : "birthday";
    } finally {
      busy = false;
      touched++;
    }
  }
  const show = (d: Day | undefined) => {
    day = d;
    to = d?.before?.work.at(-1)?.to ?? 0;
    step = "day";
  };
  const enter = (digits: string) =>
    run(async () => {
      pin = digits;
      try {
        show(await clock.press(who.id, pin, "look"));
      } catch (e) {
        if ((e as Fault).code !== "away") throw e;
        show(undefined); // no network: the presses work all the same
      }
    });
  const prove = (digits: string) =>
    run(async () => {
      proof = digits;
      try {
        await clock.press(who.id, "", "pick", { proof });
      } catch (e) {
        // Right, and only the PIN is missing now.
        if ((e as Fault).code !== "pin") throw e;
        step = "new";
      }
    });
  const choose = (digits: string) => ((picked = digits), (fault = undefined), (step = "again"));
  const again = (digits: string) =>
    run(async () => {
      if (digits !== picked) {
        step = "new";
        fault = { what: t("Das waren zwei verschiedene.", "Those were two different ones."), next: t("Wähl noch einmal vier Ziffern.", "Pick four digits once more.") };
        return;
      }
      pin = digits;
      show(await clock.press(who.id, pin, "pick", { proof }));
    });

  const stands = $derived(day?.state ?? clock.guess(who.id));
  const now = $derived(clock.minute());
  /** Minutes since a time of day; a night goes on past midnight. */
  const since = (m: number) => (now - m < -720 ? now - m + 1440 : Math.max(0, now - m));
  const long = (min: number) => (min >= 60 ? hours(min) : min === 1 ? t("einer Minute", "a minute") : t(`${min} Minuten`, `${min} minutes`));
  /** Today's stretches, the open one up to this minute. */
  const work = $derived.by(() => {
    const l = day?.work ?? [], last = l.at(-1);
    if (stands !== "in" || !last) return l;
    return [...l.slice(0, -1), { from: last.from, to: last.from + since(last.from) }];
  });
  const done = $derived(work.reduce((a, s) => a + s.to - s.from, 0) - (day?.break ?? 0));
  const rest = $derived(work.slice(1).reduce((a, s, i) => a + s.from - work[i]!.to, 0) + (day?.break ?? 0));
  const paused = $derived(work.length ? since(work.at(-1)!.to) : 0);
  // Most likely it is the break in the first part of a day, and the end once
  // most of what is due is done.
  const over = $derived(!!day && (day.due ? done >= day.due * (rest >= 15 ? 0.75 : 0.9) : done >= 6 * 60));
  const before = $derived(later ? undefined : day?.before);
  const hour = $derived(now / 60);
  const hello = $derived(hour < 11 ? t(`Guten Morgen, ${who.name}.`, `Good morning, ${who.name}.`) : hour < 17 ? t(`Hallo ${who.name}.`, `Hello ${who.name}.`) : t(`Guten Abend, ${who.name}.`, `Good evening, ${who.name}.`));

  const press = (what: Press, more: { day?: string; to?: number } = {}) =>
    run(async () => {
      const first = !work.length, d = await clock.press(who.id, pin, what, more);
      if (what === "end" || what === "hours") return d ? show(d) : ((later = true), undefined);
      const title = what === "start" ? (first ? t(`Schön, dass du da bist, ${who.name}.`, `Good to have you here, ${who.name}.`) : t(`Weiter geht es, ${who.name}.`, `On we go, ${who.name}.`)) : what === "break" ? t(`Gute Pause, ${who.name}.`, `Enjoy your break, ${who.name}.`) : t(`Schönen Feierabend, ${who.name}.`, `Have a good evening, ${who.name}.`);
      if (!d) {
        said = { title: t(`Gemerkt: ${clock.time()} Uhr.`, `Noted: ${clock.time()}.`), text: t("Gerade ist kein Netz da. Ich trage es ein, sobald es zurück ist.", "There is no network right now. I enter it as soon as it is back."), away: true };
      } else if (what === "stop" && d.state !== "done") {
        day = d;
        ended = true;
        return;
      } else {
        const sum = d.work.reduce((a, s) => a + s.to - s.from, 0) - d.break;
        said = { title, work: d.work, text: what === "start" ? (first ? t("Deine Zeit läuft.", "Your time is running.") : t(`Du warst ${long(paused).replace("einer", "eine")} in der Pause.`, `You were on a break for ${long(paused)}.`)) : what === "break" ? t("Tipp danach wieder auf deinen Namen.", "Tap your name again afterwards.") : t(`Heute waren es ${hours(sum)}. Der Tag zählt, du musst nichts mehr tun.`, `It was ${hours(sum)} today. The day counts, nothing is left to do.`) };
      }
      step = "said";
    });
  const named = (d: string) => (d === add(iso(clock.now), -1) ? t("Gestern", "Yesterday") : t(`Am ${dayName(d)}`, `On ${dayName(d)}`));
  const digits = { pin: 4, birthday: 4, code: 6, new: 4, again: 4 };
</script>

<svelte:window onpointerdown={() => touched++} onkeydown={(e) => (e.key === "Escape" ? onclose() : touched++)} />
<main>
  <button class="out" onclick={onclose}><Icon name="back" size={22} />{t("Zurück", "Back")}</button>

  {#if step === "said" && said}
    <section class="said" role="status">
      <Mascot mood={said.away ? "listen" : "happy"} size={104} />
      <h1>{said.title}</h1>
      <p class="says">{said.text}</p>
      {#if said.work?.length}<div class="bar"><DayBar work={said.work} range={axis(said.work, [360, 960])} ticks height={26} /></div>{/if}
      <i class="until"></i>
    </section>
  {:else if step === "day"}
    <section class="day">
      {#if fault}<p class="fault" role="alert"><b>{fault.what}</b> {fault.next}</p>{/if}
      {#if misfit}
        <h1>{t(`Dein Druck von ${dayName(iso(new Date(misfit.at)))}, ${clock.time(misfit.at)} Uhr, zählt nicht.`, `Your press from ${dayName(iso(new Date(misfit.at)))}, ${clock.time(misfit.at)}, does not count.`)}</h1>
        <p class="says">{misfit.why}</p>
        <div class="big"><button class="go" onclick={() => clock.seen(who.id)}>{t("Verstanden", "Understood")}</button></div>
      {:else if ended}
        <h1>{t("Hattest du heute Pause?", "Did you have a break today?")}</h1>
        <p class="says">{t(`Bei ${hours(done)} gehören ${day!.rest} Minuten dazu, gedrückt hast du keine. Sag, wie es war.`, `With ${hours(done)} there should be ${day!.rest} minutes, and you pressed none. Say how it was.`)}</p>
        <div class="big">
          <button class="go" disabled={busy} onclick={() => press("rest", { to: day!.rest })}>{t(`Ja, ${day!.rest} Minuten`, `Yes, ${day!.rest} minutes`)}</button>
          <button class="and" disabled={busy} onclick={() => press("rest", { to: 0 })}>{t("Nein, durchgearbeitet", "No, I worked through")}</button>
        </div>
      {:else if before}
        <h1>{before.forgot ? t(`${named(before.day)} hast du dich nicht abgemeldet.`, `${named(before.day)} you did not clock out.`) : t(`${named(before.day)} ist noch offen.`, `${named(before.day)} is still open.`)}</h1>
        <p class="says">{t(`Angefangen hast du um ${hm(before.work[0]!.from)} Uhr. Bis wann warst du da?`, `You started at ${hm(before.work[0]!.from)}. Until when were you here?`)}{before.break ? t(` ${before.break} Minuten Pause sind abgezogen.`, ` ${before.break} minutes of break are taken off.`) : ""}</p>
        <div class="until-when">
          <button aria-label={t("−15 Minuten", "−15 minutes")} disabled={to - 15 <= before.work.at(-1)!.from} onclick={() => (to -= 15)}>−15</button>
          <b aria-live="polite">{hm(to)}</b>
          <button aria-label={t("+15 Minuten", "+15 minutes")} onclick={() => (to += 15)}>+15</button>
        </div>
        <div class="big">
          <button class="go" disabled={busy} onclick={() => press("end", { day: before.day, to })}>{t(`Ja, bis ${hm(to)} Uhr`, `Yes, until ${hm(to)}`)}</button>
          <button class="and" onclick={() => (later = true)}>{t("Später", "Later")}</button>
        </div>
      {:else}
        <h1>{stands === "in" ? t(`Du bist seit ${work.length ? hm(work[0]!.from) + " Uhr" : "vorhin"} da.`, `You have been here since ${work.length ? hm(work[0]!.from) : "earlier"}.`) : stands === "break" ? paused ? t(`Pause seit ${long(paused)}.`, `On a break for ${long(paused)}.`) : t("Du machst Pause.", "You are on a break.") : stands === "done" ? t("Für heute bist du fertig.", "You are done for today.") : hello}</h1>
        {#if !day}<p class="says">{t("Gerade ist kein Netz da, deinen Tag sehe ich nicht. Drück, was stimmt, ich merke mir die Zeit.", "There is no network right now, I cannot see your day. Press what is right, I remember the time.")}</p>
        {:else if work.length}
          <div class="bar"><DayBar {work} running={stands === "in"} range={axis(work, [360, 960])} ticks height={26} /></div>
          <dl>
            <div><dt>{t("Gearbeitet", "Worked")}</dt><dd>{hours(done)}</dd></div>
            <div><dt>{t("Pause", "Break")}</dt><dd>{hours(rest + (stands === "break" ? paused : 0))}</dd></div>
            {#if day.hours !== undefined}<div><dt>{t("Zeitkonto", "Time account")}</dt><dd>{account(day.hours)}</dd></div>{/if}
          </dl>
        {:else if day.hours !== undefined}<p class="says">{t(`Auf deinem Zeitkonto sind ${account(day.hours)}.`, `Your time account stands at ${account(day.hours)}.`)}</p>{/if}
        <div class="big">
          {#if stands === "in"}
            {#if over}
              <button class="go" disabled={busy} onclick={() => press("stop")}>{t("Feierabend", "Done for today")}</button>
              <button class="and" disabled={busy} onclick={() => press("break")}>{t("Pause", "Break")}</button>
            {:else}
              <button class="go" disabled={busy} onclick={() => press("break")}>{t("Pause", "Break")}</button>
              <button class="and" disabled={busy} onclick={() => press("stop")}>{t("Feierabend", "Done for today")}</button>
            {/if}
          {:else if stands === "break"}
            <button class="go" disabled={busy} onclick={() => press("start")}>{t("Weiter geht es", "Back to work")}</button>
            <button class="and" disabled={busy} onclick={() => press("stop")}>{t("Feierabend", "Done for today")}</button>
          {:else if stands === "done"}
            <button class="go" onclick={onclose}>{t("Schönen Feierabend", "Have a good evening")}</button>
            <button class="and" disabled={busy} onclick={() => press("start")}>{t("Doch noch einmal anfangen", "Start once more after all")}</button>
          {:else}
            <button class="go" disabled={busy} onclick={() => press("start")}>{t("Los geht’s", "Let’s go")}</button>
            {#if !day}<button class="and" disabled={busy} onclick={() => press("break")}>{t("Pause", "Break")}</button><button class="and" disabled={busy} onclick={() => press("stop")}>{t("Feierabend", "Done for today")}</button>{/if}
          {/if}
        </div>
        {#if day}<button class="show" disabled={busy} onclick={() => press("hours", { to: day!.hours === undefined ? 1 : 0 })}><Icon name="eye" size={18} />{day.hours === undefined ? t("Mein Zeitkonto zeigen", "Show my time account") : t("Zeitkonto ausblenden", "Hide my time account")}</button>{/if}
      {/if}
    </section>
  {:else}
    <section class="ask">
      <div class="q">
        <Avatar name={`${who.name} ${who.short.slice(1)}`} size={96} />
        {#if step === "pin"}<h1>{t(`Hallo ${who.name}. Deine PIN?`, `Hello ${who.name}. Your PIN?`)}</h1>
        {:else if step === "birthday"}<h1>{t(`Hallo ${who.name}. Zum ersten Mal hier?`, `Hello ${who.name}. First time here?`)}</h1><p class="says">{t("Damit ich weiß, dass du es bist: Tag und Monat deines Geburtstags. Der 7. April ist 0704.", "So that I know it is you: day and month of your birthday. 7 April is 0704.")}</p>
        {:else if step === "code"}<h1>{t(`Hallo ${who.name}. Dein Code?`, `Hello ${who.name}. Your code?`)}</h1><p class="says">{t("Deine Leitung oder die Personalstelle gibt dir sechs Ziffern. Damit wählst du deine PIN.", "Your lead or who looks after people gives you six digits. With them you pick your PIN.")}</p>
        {:else if step === "new"}<h1>{t("Wähl deine PIN.", "Pick your PIN.")}</h1><p class="says">{t("Vier Ziffern, die nur du kennst. Sag sie niemandem, auch deiner Leitung nicht.", "Four digits only you know. Tell nobody, not even your lead.")}</p>
        {:else}<h1>{t("Und noch einmal.", "And once more.")}</h1><p class="says">{t("So bist du sicher, dass sie stimmt.", "So that you can be sure it is right.")}</p>{/if}
        {#if fault}<p class="fault" role="alert"><b>{fault.what}</b> {fault.next}</p>
        {:else if step === "pin" && forgotten}<p class="says">{t("Deine Leitung oder die Personalstelle gibt dir einen Code für eine neue.", "Your lead or who looks after people gives you a code for a new one.")}</p>{/if}
        {#if step === "pin"}<button class="show" onclick={() => (forgotten ? (step = "code") : (forgotten = true))}>{forgotten ? t("Ich habe einen Code", "I have a code") : t("PIN vergessen?", "Forgot your PIN?")}</button>{/if}
      </div>
      <Pad length={digits[step as keyof typeof digits]} show={step === "birthday" || step === "code"} {busy} {wrong} onfull={step === "pin" ? enter : step === "new" ? choose : step === "again" ? again : prove} />
    </section>
  {/if}
</main>

<style>
  main {
    display: grid;
    min-height: 100dvh;
    padding: max(20px, env(safe-area-inset-top)) max(24px, env(safe-area-inset-right)) max(20px, env(safe-area-inset-bottom)) max(24px, env(safe-area-inset-left));
    animation: fadein 0.2s var(--ease) both;
  }
  section {
    grid-area: 1 / 1;
    place-self: center;
    display: grid;
    justify-items: center;
    gap: clamp(14px, 3dvh, 28px);
    width: 100%;
    max-width: 640px;
    padding-top: 64px;
    text-align: center;
  }
  h1 {
    font-size: clamp(1.875rem, 6vmin, 3.25rem);
    font-weight: 700;
    line-height: 1.1;
    letter-spacing: -0.02em;
    text-wrap: balance;
  }
  .says {
    max-width: 42ch;
    font-size: clamp(1.125rem, 2.4vmin, 1.375rem);
    text-wrap: balance;
  }
  .out {
    grid-area: 1 / 1;
    place-self: start;
    z-index: 1;
    display: inline-flex;
    align-items: center;
    gap: 10px;
    min-height: 56px;
    padding: 0 22px 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--field);
    color: var(--ink);
    font-size: 1.125rem;
    font-weight: 600;
  }
  .q {
    display: grid;
    justify-items: center;
    gap: 14px;
  }
  .fault {
    max-width: 40ch;
    padding: 14px 20px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 2px var(--ink);
    line-height: 1.4;
  }
  .big {
    display: flex;
    flex-wrap: wrap;
    gap: 14px;
    width: 100%;
  }
  .go,
  .and {
    border: 0;
    border-radius: var(--r-screen);
    font-weight: 700;
    line-height: 1.15;
    transition: scale var(--d1) var(--ease);
  }
  .go {
    flex: 1 1 100%;
    min-height: clamp(110px, 20dvh, 180px);
    background: var(--primary);
    color: var(--on-primary);
    font-size: clamp(2rem, 6.4vmin, 3.5rem);
  }
  .and {
    flex: 1 1 200px;
    min-height: 84px;
    padding: 0 20px;
    background: var(--field);
    color: var(--ink);
    font-size: clamp(1.25rem, 3vmin, 1.625rem);
  }
  .go:active,
  .and:active {
    scale: 0.97;
  }
  .go:disabled,
  .and:disabled {
    opacity: 0.6;
  }
  .show {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    min-height: 52px;
    padding: 0 18px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--t2);
    font-size: 1.0625rem;
    font-weight: 500;
  }
  .bar {
    width: 100%;
  }
  .bar :global(small) {
    font-size: 0.9375rem;
  }
  dl {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 12px 44px;
  }
  dt {
    color: var(--t2);
  }
  dd {
    font-size: clamp(1.625rem, 4.4vmin, 2.25rem);
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .until-when {
    display: flex;
    align-items: center;
    gap: clamp(14px, 4vw, 32px);
  }
  .until-when b {
    min-width: 4.4ch;
    font-size: clamp(3.25rem, 11vmin, 5.75rem);
    letter-spacing: -0.03em;
    font-variant-numeric: tabular-nums;
  }
  .until-when button {
    width: clamp(72px, 14vmin, 104px);
    height: clamp(72px, 14vmin, 104px);
    border: 0;
    border-radius: 50%;
    background: var(--field);
    color: var(--ink);
    font-size: 1.5rem;
    font-weight: 700;
  }
  .until-when button:disabled {
    opacity: 0.35;
  }
  /* How long until it is everyone's again. */
  .until {
    display: block;
    width: 160px;
    height: 5px;
    border-radius: 9px;
    background: var(--light);
    transform-origin: left;
    animation: until 6s linear both;
  }
  @keyframes until {
    to {
      transform: scaleX(0);
    }
  }
  @media (orientation: landscape) and (max-height: 900px) {
    .ask {
      grid-template-columns: 1fr auto;
      align-items: center;
      max-width: 980px;
      padding-top: 0;
    }
    .day,
    .said {
      max-width: 760px;
      padding-top: 0;
    }
  }
  @media (max-width: 480px) {
    main {
      padding-inline: 16px;
    }
    .ask :global(.a) {
      --sz: 72px !important;
    }
    .q {
      gap: 10px;
    }
    dl {
      column-gap: 24px;
    }
  }
  @media (max-height: 460px) {
    main {
      padding-block: 10px;
    }
    .day h1 {
      padding-inline: 130px;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    main {
      animation: none;
    }
    .until {
      visibility: hidden;
    }
  }
  @media (prefers-contrast: more) {
    .says,
    .show,
    dt {
      color: var(--ink);
    }
    .and,
    .out,
    .until-when button {
      box-shadow: inset 0 0 0 2px var(--ink);
    }
  }
</style>
