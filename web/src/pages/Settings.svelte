<script lang="ts">
  // The company's own rules. Every one works without anyone choosing it, so
  // each says what it does and can be left alone.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, lang, signOut, t, tell, type Me } from "@cell/app";
  import Avatar from "@cell/app/Avatar.svelte";
  import Fault from "@cell/app/Fault.svelte";
  import Install from "@cell/app/Install.svelte";
  import Log from "@cell/app/Log.svelte";
  import Look from "@cell/app/Look.svelte";
  import Routines from "@cell/app/Routines.svelte";
  import { api, type Rules } from "../api.ts";
  import Special from "../parts/Special.svelte";
  import Clocks from "../parts/Clocks.svelte";
  import SwapRule from "../parts/SwapRule.svelte";
  import InsurerCard from "../parts/accident/InsurerCard.svelte";
  import TradeCard from "../parts/TradeCard.svelte";
  import { dayName, longDay, regions } from "../words.ts";
  import Privacy from "@cell/app/Privacy.svelte";
  import House from "../parts/House.svelte";
  import OwnCalendar from "../parts/OwnCalendar.svelte";
  let { me }: { me: Me } = $props();
  const may = $derived(!!me.more.hr || me.person.admin);
  const rules = data(async () => (may ? api.getRules({}) : undefined), ["settings", "freedays"]);
  const staff = data(() => api.listStaff({}), ["people"]);
  const s = $derived(rules.value?.settings);
  const here = $derived(staff.value?.people.filter((p) => p.stage === "here" && p.mail) ?? []);
  const doing = new Doing();
  type Change = Parameters<typeof api.keepRules>[0];
  const keep = (c: Change) => doing.do(async () => (rules.set(await api.keepRules(c)), tell(t("Gilt ab jetzt.", "Holds from now on."), { undo: true })));
  const set = (k: keyof Rules["settings"]) => (e: Event) => {
    const v = (e.currentTarget as HTMLInputElement).value.trim();
    if (v !== String(s?.[k] ?? "")) void keep({ [k]: v } as Change);
  };
  const dv = $derived(s?.datev ?? { adviser: "", client: "", hours: "", extra: "", sunday: "", holiday: "", night: "" });
  const datev = (k: keyof typeof dv) => (e: Event) => {
    const v = (e.currentTarget as HTMLInputElement).value.trim();
    if (v !== dv[k]) void keep({ datev: { ...dv, [k]: v } });
  };
  let free = $state(""), what = $state("");
  const add = () => doing.do(async () => (rules.set(await api.keepFreeDay({ day: free, name: what.trim() || undefined, share: 1 })), (free = what = "")));
  const own = $derived(rules.value?.free ?? []);
  const groups = $derived<[string, string][]>(may && s ? [["firm", t("Firma", "Company")], ["off", t("Urlaub", "Leave")], ["hours", t("Zeit und Lohn", "Time and pay")], ["you", t("Für dich", "For you")]] : []);
  const orders = $derived(
    me.more.hr
      ? [t("Jeden Montag um 8 Uhr: Wer ist diese Woche nicht da, und wo wird es eng?", "Every Monday at 8: who is away this week, and where does it get tight?"), t("Am 20. jedes Monats: Was fehlt noch für den Lohn?", "On the 20th of every month: what is still missing for the payroll?"), t("Jeden Freitag um 14 Uhr: Welche Bewerbungen warten auf eine Antwort?", "Every Friday at 2 pm: which applications wait for an answer?")]
      : me.more.lead
        ? [t("Jeden Montag um 8 Uhr: Wer aus meinem Team ist diese Woche nicht da?", "Every Monday at 8: who of my team is away this week?"), t("Jeden Donnerstag um 15 Uhr: Fehlt nächste Woche noch jemand im Plan?", "Every Thursday at 3 pm: is anybody still missing in next week's plan?")]
        : [t("Am 1. jedes Monats: Wie viel Urlaub habe ich noch, und wie steht mein Zeitkonto?", "On the 1st of every month: how much leave do I have left, and how does my time account stand?"), t("Jeden Freitag um 16 Uhr: Welche Tage habe ich noch nicht bestätigt?", "Every Friday at 4 pm: which days have I not confirmed yet?")],
  );
  // The place one came for, once it is there.
  $effect(() => {
    if ((s || !may) && location.hash) document.querySelector(location.hash)?.scrollIntoView({ block: "start" });
  });
  const types: [keyof typeof dv, string][] = [["hours", t("Lohnart Stunden", "Wage type hours")], ["extra", t("Lohnart Mehrarbeit", "Wage type overtime")], ["night", t("Lohnart Nacht", "Wage type night")], ["sunday", t("Lohnart Sonntag", "Wage type Sunday")], ["holiday", t("Lohnart Feiertag", "Wage type holiday")]];
</script>

<div class="page">
  <header class="head"><h1 class="headline">{may ? t("So arbeitet ihr.", "How you work.") : t("Einstellungen", "Settings")}</h1>{#if may}<p class="lead">{t("Alles hier funktioniert auch, ohne dass du etwas änderst. Was du änderst, gilt sofort.", "Everything here works without you changing anything. What you change holds at once.")}</p>{/if}</header>
  {#if rules.fault}<Fault fault={rules.fault} again={rules.again} />{/if}
  {#if groups.length > 2}<nav class="acts" aria-label={t("Auf dieser Seite", "On this page")}>{#each groups as [id, w] (id)}<a class="b" href="#{id}">{w}</a>{/each}</nav>{/if}
  {#if may && s}
    <section class="group" id="firm">
      <h2 class="t-title">{t("Eure Firma", "Your company")}</h2>
      <div class="two">
        <div>
          <section class="card" id="company">
            <h2 class="ct"><Icon name="home" />{t("Name und Anschrift", "Name and address")}</h2>
            <div class="stack">
              <label class="field"><span>{t("Name, wie er im Vertrag steht", "Name as it stands in a contract")}</span><input value={s.company} onchange={set("company")} /></label>
              <div class="pair">
                <label class="field"><span>{t("Straße und Hausnummer", "Street and number")}</span><input value={s.street} onchange={set("street")} /></label>
                <label class="field"><span>{t("Postleitzahl und Ort", "Postcode and town")}</span><input value={s.town} onchange={set("town")} /></label>
              </div>
              <label class="field"><span>{t("Bundesland, für die Feiertage", "State, for the public holidays")}</span><select value={s.region} onchange={set("region")}>{#each regions as [k, n] (k)}<option value={k}>{n}</option>{/each}</select></label>
              <label class="field"><span>{t("Sprache der Mails an alle", "Language of mails to everyone")}</span><select value={s.lang} onchange={set("lang")}><option value="de">Deutsch</option><option value="en">English</option></select></label>
              {#if s.region === "BY"}{@const w = t("Am 15. August ist bei euch Feiertag", "August 15 is a public holiday where you are")}<div class="sw-row"><div><b>{w}</b><small>{t("Mariä Himmelfahrt ist in den meisten bayerischen Gemeinden frei, aber nicht in allen.", "Assumption Day is off in most Bavarian towns, but not in all.")}</small></div><button class="sw" role="switch" aria-checked={s.assumption} aria-label={w} disabled={doing.now} onclick={() => keep({ assumption: !s!.assumption })}></button></div>{/if}
            </div>
          </section>
          <section class="card" id="who">
            <h2 class="ct"><Icon name="team" />{t("Wer kümmert sich um das Personal?", "Who looks after people?")}</h2>
            <p class="says small">{t("Diese Menschen sehen alle Akten, auch Gehälter. Solange hier niemand steht, sind es die Admins der Plattform.", "They see every file, pay included. While nobody stands here, the platform's admins do it.")}</p>
            <ul class="hr">
              {#each s.hr as id (id)}{@const p = staff.value?.people.find((x) => x.id === id)}<li><Avatar name={p?.name ?? "?"} size={30} /><span>{p?.name ?? ""}</span><button class="b" disabled={doing.now} onclick={() => keep({ hr: s!.hr.filter((x) => x !== id) })}>{t("Nicht mehr", "No longer")}</button></li>{/each}
            </ul>
            <select class="in" value="" disabled={doing.now} aria-label={t("Jemanden dazunehmen", "Add someone")} onchange={(e) => (e.currentTarget.value && void keep({ hr: [...s!.hr, e.currentTarget.value] }), (e.currentTarget.value = ""))}><option value="">{t("Jemanden dazunehmen", "Add someone")}</option>{#each here.filter((p) => !s!.hr.includes(p.id)) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
          </section>
          <section class="card" id="talks">
            <h2 class="ct"><Icon name="chat" />{t("Gespräche", "Talks")}</h2>
            <div class="sw-row"><div><b>{t("Einmal im Jahr in Ruhe reden", "Talk in peace once a year")}</b><small>{t("Ich erinnere jede Leitung zur passenden Zeit an ein Gespräch mit ihren Leuten, ohne Noten und ohne Bogen. Was die beiden besprechen, bleibt bei ihnen.", "I remind every lead at a good time to talk with their people, without grades or a form. What the two talk about stays with them.")}</small></div><button class="sw" role="switch" aria-checked={s.talks} aria-label={t("Einmal im Jahr in Ruhe reden", "Talk in peace once a year")} disabled={doing.now} onclick={() => keep({ talks: !s!.talks })}></button></div>
          </section>
        </div>
        <div>
          {#if me.more.hr}<TradeCard /><InsurerCard insurer={s.accidentInsurer} number={s.accidentNumber} ondone={rules.again} />{/if}
          <House {me} />
        </div>
      </div>
    </section>
    <section class="group" id="off">
      <h2 class="t-title">{t("Urlaub und freie Tage", "Leave and days off")}</h2>
      <div class="two">
        <div>
          <section class="card">
            <h2 class="ct"><Icon name="sun" />{t("Urlaub und Krankheit", "Leave and sickness")}</h2>
            <div class="stack">
              <div class="sw-row"><div><b>{t("Über jeden Urlaub entscheidet ein Mensch", "A person decides on every leave")}</b><small>{t("Aus: Was niemandem in die Quere kommt, steht sofort fest, und die Leitung erfährt es.", "Off: what gets in nobody's way is settled at once, and the lead hears of it.")}</small></div><button class="sw" role="switch" aria-checked={s.leaveAsk} aria-label={t("Über jeden Urlaub entscheidet ein Mensch", "A person decides on every leave")} disabled={doing.now} onclick={() => keep({ leaveAsk: !s!.leaveAsk })}></button></div>
              <label class="field"><span>{t(`Höchstens so viel vom Team darf zugleich weg sein: ${s.away} Prozent`, `At most this much of a team may be away at once: ${s.away} percent`)}</span><input type="range" min="10" max="100" step="10" value={s.away} onchange={(e) => keep({ away: +e.currentTarget.value })} /></label>
              <div class="pair">
                <label class="field"><span>{t("Urlaubstage im Jahr", "Days of leave a year")}</span><input type="number" min="20" max="60" value={s.leave} onchange={(e) => keep({ leave: +e.currentTarget.value })} /></label>
                <label class="field"><span>{t("Resturlaub verfällt am", "Left-over leave lapses on")}</span><select value={s.lapse} onchange={set("lapse")}><option value="03-31">{t("31. März", "31 March")}</option><option value="06-30">{t("30. Juni", "30 June")}</option><option value="12-31">{t("31. Dezember, ein Jahr später", "31 December, a year later")}</option></select></label>
                <label class="field"><span>{t("Krankschreibung ab dem", "Doctor's note from the")}</span><select value={s.doctorOn} onchange={(e) => keep({ doctorOn: +e.currentTarget.value })}>{#each [1, 2, 3, 4] as n (n)}<option value={n}>{t(`${n}. Tag`, ["first", "second", "third", "fourth"][n - 1] + " day")}</option>{/each}</select></label>
                <label class="field"><span>{t("Kind krank oder Pflege: Gehalt läuft weiter", "Sick child or care: pay goes on for")}</span><select value={s.carePaid} onchange={(e) => keep({ carePaid: +e.currentTarget.value })}>{#each [0, 1, 2, 3, 5, 10] as n (n)}<option value={n}>{n ? t(n === 1 ? "einen Arbeitstag" : `${n} Arbeitstage`, n === 1 ? "one working day" : `${n} working days`) : t("gar nicht, die Kasse zahlt", "not at all, the insurer pays")}</option>{/each}</select></label>
              </div>
            </div>
          </section>
        </div>
        <div>
          <section class="card">
            <h2 class="ct"><Icon name="calendar" />{t("Eigene freie Tage", "Days off of your own")}</h2>
            <p class="says small">{t("Die gesetzlichen Feiertage kenne ich. Hier kommen Tage dazu, an denen bei euch alle frei haben, zum Beispiel Heiligabend.", "I know the public holidays. Add days here when everyone of you is off, such as Christmas Eve.")}</p>
            <ul class="hr">{#each own as d (d.day)}<li><span><b>{d.name}</b> <span class="t2">{dayName(d.day, "short")}, {longDay(d.day)}{d.share < 1 ? t(", halber Tag", ", half a day") : ""}</span></span><button class="b q round" aria-label={t(`${d.name} weg`, `Remove ${d.name}`)} disabled={doing.now} onclick={() => doing.do(async () => rules.set(await api.keepFreeDay({ day: d.day, share: 0 })))}><Icon name="x" size={12} /></button></li>{/each}</ul>
            <form class="add" onsubmit={(e) => (e.preventDefault(), add())}><input class="in" type="date" bind:value={free} required aria-label={t("Tag", "Day")} /><input class="in" bind:value={what} placeholder={t("Wie heißt er?", "What is it called?")} aria-label={t("Name", "Name")} /><button class="b" disabled={!free || doing.now}>{t("Dazu", "Add")}</button></form>
          </section>
          <Special gifts={s.special} busy={doing.now} keep={(special) => keep({ special })} />
        </div>
      </div>
    </section>
    <section class="group" id="hours">
      <h2 class="t-title">{t("Zeit und Lohn", "Time and pay")}</h2>
      <div class="two">
        <div>
          <section class="card">
            <h2 class="ct"><Icon name="clock" />{t("Arbeitszeit", "Working time")}</h2>
            <div class="stack">
              <div class="pair">
                <label class="field"><span>{t("Volle Woche in Stunden", "Full week in hours")}</span><input type="number" min="1" max="48" step="0.5" value={s.weekly / 60} onchange={(e) => keep({ weekly: Math.round(+e.currentTarget.value * 60) })} /></label>
                <label class="field"><span>{t("Zeitkonto: Vorschlag ab Stunden", "Time account: suggest from hours")}</span><input type="number" min="0" max="400" value={s.hours} onchange={(e) => keep({ hours: +e.currentTarget.value })} /></label>
              </div>
              <SwapRule swaps={s.swaps} busy={doing.now} keep={(swaps) => keep({ swaps })} />
            </div>
          </section>
          {#if me.more.hr || me.more.lead}<Clocks />{/if}
        </div>
        <div>
          <section class="card" id="payroll">
            <h2 class="ct"><Icon name="card" />{t("Wer rechnet den Lohn ab?", "Who runs the payroll?")}</h2>
            <div class="stack">
              <label class="field"><span>{t("Mailadresse des Lohn- oder Steuerbüros", "Mail address of the payroll or tax office")}</span><input type="email" value={s.adviser ?? ""} onchange={set("adviser")} placeholder="lohn@…" /></label>
              <div class="field"><span>{t("Was bekommen sie?", "What do they get?")}</span><div class="seg" role="radiogroup" aria-label={t("Was bekommen sie?", "What do they get?")}>{#each [["table", t("Tabelle", "Table")], ["lodas", "DATEV LODAS"], ["lug", "DATEV Lohn und Gehalt"]] as [k, w] (k)}<button role="radio" aria-checked={s.payroll === k} disabled={doing.now} onclick={() => keep({ payroll: k })}>{w}</button>{/each}</div></div>
              {#if s.payroll === "table"}<p class="says small">{t("Die Tabelle kann jedes Lohnbüro lesen. Etwas anderes brauchst du nur, wenn es danach fragt.", "Every payroll office can read the table. You need something else only if they ask for it.")}</p>
              {:else}
                <p class="says small">{t("Diese Nummern kennt euer Lohnbüro. Frag einmal danach, dann passt jede Datei von selbst.", "Your payroll office knows these numbers. Ask once, then every file fits by itself.")}</p>
                <div class="pair">
                  <label class="field"><span>{t("Beraternummer", "Adviser number")}</span><input inputmode="numeric" value={dv.adviser} onchange={datev("adviser")} /></label>
                  <label class="field"><span>{t("Mandantennummer", "Client number")}</span><input inputmode="numeric" value={dv.client} onchange={datev("client")} /></label>
                  {#each types as [k, w] (k)}<label class="field"><span>{w}</span><input inputmode="numeric" value={dv[k]} onchange={datev(k)} /></label>{/each}
                </div>
              {/if}
            </div>
          </section>
        </div>
      </div>
    </section>
  {/if}
  <section class="group" id="you">
    <h2 class="t-title">{me.more.hr ? t("Für dich und eure Daten", "For you, and your data") : t("Für dich", "For you")}</h2>
    <div class="two">
      <div>
        <section class="card">
          <h2 class="ct"><Icon name="palette" />{t("Wie es für dich aussieht", "How it looks to you")}</h2>
          <Look />
          <hr />
          <div class="meline"><Avatar name={me.person.name} size={36} /><div><b>{me.person.name}</b><small>{me.person.email}</small></div>{#if !me.demo}<button class="b" onclick={signOut}>{t("Abmelden", "Sign out")}</button>{/if}</div>
        </section>
        <OwnCalendar />
        <Install />
      </div>
      <div>
        <section class="card" id="routines">
          <h2 class="ct"><Icon name="clock" />{t("Mach das regelmäßig für mich", "Do this for me regularly")}</h2>
          <p class="says small gap0">{t("Ich tue es von selbst, immer wieder. Was ich finde, liegt dann auf Heute.", "I do it by myself, again and again. What I find is then on Today.")}</p>
          <Routines ideas={orders} />
        </section>
        {#if !may}{#if me.more.lead}<Clocks />{/if}<House {me} />{/if}
        {#if me.more.hr}
          <section class="card" id="take">
            <h2 class="ct"><Icon name="files" />{t("Eure Daten gehören euch", "Your data is yours")}</h2>
            <p class="says">{t("Alles auf einmal: Tabellen für Excel und ein Ordner mit den Dokumenten für jeden. Zum Aufheben oder für ein anderes Programm.", "All of it at once: tables for Excel and a folder with the papers for each person. To keep, or for another program.")}</p>
            <div class="acts gap"><a class="b l" href="/api/archive/company.zip?lang={lang}" download>{t("Alles herunterladen", "Download everything")}</a></div>
            <p class="says small gap">{t("Darin stehen Gehälter, Krankheitstage und Bankverbindungen. Leg die Datei nur dorthin, wo sonst niemand hineinsieht.", "It holds pay, sick days and bank accounts. Keep it only where nobody else can look.")}</p>
          </section>
        {/if}
        <Privacy />
      </div>
    </div>
  </section>
  <section class="card">
    <h2 class="ct"><Icon name="log" />{me.more.hr ? t("Was hier passiert ist", "What happened here") : t("Was du hier gemacht hast", "What you did here")}</h2>
    <Log limit={20} />
  </section>
</div>

<style>
  .group {
    display: grid;
    gap: var(--s4);
    margin-top: var(--s5);
  }
  .group,
  .group :global(.card) {
    scroll-margin-top: 24px;
  }
  .gap {
    margin-top: 14px;
  }
  .gap0 {
    margin-bottom: 14px;
  }
  small {
    display: block;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
    line-height: 1.45;
  }
  .hr {
    display: grid;
    gap: 10px;
    margin: 14px 0;
  }
  .hr li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .hr li > span {
    flex: 1;
  }
  .sw-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 20px;
  }
  .add {
    display: grid;
    grid-template-columns: 9.375rem minmax(0, 1fr) auto;
    gap: 8px;
  }
  .add .b {
    height: 40px;
  }
  input[type="range"] {
    min-height: 0 !important;
    padding: 0 !important;
    background: none !important;
    accent-color: var(--ink);
  }
  hr {
    margin: 20px 0;
    border: 0;
    border-top: 1px solid var(--field);
  }
  .meline {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .meline > div {
    flex: 1;
  }
  @media (max-width: 45em) {
    .add {
      grid-template-columns: 1fr auto;
    }
    .add input:last-of-type {
      grid-row: 2;
      grid-column: 1 / -1;
    }
  }
</style>
