<script lang="ts">
  // Somebody got hurt: one sentence and it is written down. What is still open
  // comes after it, one question at a time, and can be left.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, Doing, first as firstName, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type AccidentPaper } from "../../api.ts";
  import { add, iso } from "../../words.ts";
  import SickSheet from "../SickSheet.svelte";
  import Asks from "./Asks.svelte";
  import LinkSheet from "./LinkSheet.svelte";
  import { on, when } from "./accident.ts";
  let { me, person, name = "", onclose, ondone }: { /** Whoever leads others writes it down for them too. */ me?: Me; person?: string; name?: string; onclose: () => void; ondone?: () => void } = $props();
  const today = iso(new Date());
  const staff = data(async () => (me && (me.more.hr || me.more.lead) ? (await api.listStaff({})).people.filter((p) => p.id !== me!.more.id && p.stage !== "left" && (me!.more.hr || p.lead === me!.more.id)) : []), ["people"]);
  let words = $state(""), who = $state<string>(), day = $state<string>(), other = $state(false), sick = $state(false), link = $state(false);
  let paper = $state.raw<AccidentPaper>(), skipped = $state<string[]>([]);
  // „Tom ist gestern gestürzt“ says who it was and when. Two of one name are asked about.
  const said = $derived(words.toLowerCase().split(/[^\p{L}-]+/u));
  const named = $derived.by(() => {
    const l = staff.value?.filter((p) => said.includes(firstName(p.name).toLowerCase())) ?? [];
    return l.length === 1 && !["ich", "mich", "mir", "i", "my", "myself"].some((w) => said.includes(w)) ? l[0]!.id : undefined;
  });
  const guess = $derived(said.some((w) => w === "gestern" || w === "yesterday") ? add(today, -1) : said.some((w) => /^(vorgestern|(mon|diens|donners|frei|sams|sonn)tag|mittwoch|(mon|tues|wednes|thurs|fri|satur|sun)day)$/.test(w)) ? "" : today);
  const at = $derived(day ?? guess);
  const whom = $derived(who ?? named ?? "");
  // A driver, a customer: they have no file here, only their name.
  let guest = $state("");
  const out = $derived(!person && whom === "outside");
  const hurt = $derived(person ?? (whom || undefined));
  const its = $derived(out ? guest.trim() : firstName(name || staff.value?.find((p) => p.id === hurt)?.name || ""));
  const doing = new Doing();
  const save = (second = false) =>
    doing.do(async () => {
      // A rule reads the day and the time, a model the rest; without either it is asked.
      const heard = await api.readAccident({ words }).catch(() => ({}) as Awaited<ReturnType<typeof api.readAccident>>);
      paper = await api.noteAccident({ ...heard, person: out ? undefined : hurt, outsider: out ? guest.trim() : undefined, what: words.trim(), day: day || heard.day || at || today, second: second || undefined });
      tell(t("Ist aufgeschrieben.", "It is written down."), { undo: true });
      ondone?.();
    }, true);
  const open = $derived(paper?.asks.filter((x) => !skipped.includes(x.field)) ?? []);
  const facts = $derived(
    paper
      ? ([
          [t("Wann", "When"), when(paper)],
          [t("Wo", "Where"), [paper.way ? t("auf dem Arbeitsweg", "on the way") : "", paper.place].filter(Boolean).join(", ")],
          [t("Verletzt", "Hurt"), paper.injury],
          [t("Geholfen", "Helped"), paper.aid],
          [t("Gesehen", "Seen by"), paper.witness],
        ].filter(([, v]) => v) as [string, string][])
      : [],
  );
</script>

{#if sick && paper}<SickSheet person={hurt} name={hurt ? its : ""} accident={paper.id} {onclose} {ondone} />
{:else if link && paper?.link}<LinkSheet {...paper.link} {onclose} {ondone} />
{:else}
  <Sheet title={paper ? (out ? t(`Unfall: ${its}`, `Accident: ${its}`) : hurt ? t(`Der Unfall von ${its}`, `${its}'s accident`) : t("Gute Besserung", "Get well soon")) : person ? t(`${its} hat sich verletzt`, `${its} got hurt`) : me?.more.hr || me?.more.lead ? t("Hat sich jemand verletzt?", "Did somebody get hurt?") : t("Hast du dich verletzt?", "Did you get hurt?")} {onclose}>
    {#if !paper}
      <form class="stack" id="hurt" onsubmit={(e) => (e.preventDefault(), words.trim() && save())}>
        <p class="hint"><Icon name="warn" size={16} /><span>{t("Ist es schlimm, ruf zuerst ", "If it is bad, first call ")}<a href="tel:112">112</a>{t(". Das hier hat Zeit.", ". This can wait.")}{#if person || me?.more.hr || me?.more.lead}{" "}{t("Ist jemand gestorben oder schwer verletzt, oder sind es mehrere, ruf danach gleich eure Unfallversicherung und die Arbeitsschutzbehörde an.", "If somebody died or is badly hurt, or several people are, call your accident insurer and the state's safety authority right after.")}{/if}</span></p>
        <!-- svelte-ignore a11y_autofocus -->
        <label class="field"><span>{t("Was ist passiert? Ein Satz reicht.", "What happened? One sentence is enough.")}</span><textarea bind:value={words} rows="3" maxlength="4000" autofocus placeholder={person ? t("Ist auf der Treppe ausgerutscht, das Knie ist geprellt", "Slipped on the stairs, the knee is bruised") : t("Ich habe mich am Blech verbrannt, linker Unterarm", "I burnt myself on a tray, left forearm")}></textarea></label>
        {#if !person}
          <label class="field"><span>{t("Wer hat sich verletzt?", "Who got hurt?")}</span><select value={whom} onchange={(e) => (who = e.currentTarget.value)}><option value="">{t("Ich", "I did")}</option>{#each staff.value ?? [] as p (p.id)}<option value={p.id}>{p.name}</option>{/each}<option value="outside">{t("Jemand, der hier nicht arbeitet", "Somebody who does not work here")}</option></select></label>
          {#if out}<label class="field"><span>{t("Name, oder wer es war", "The name, or who it was")}</span><input bind:value={guest} maxlength="200" required autocomplete="off" placeholder={t("Fahrer vom Lieferanten", "The supplier's driver")} /></label>{/if}
        {/if}
        <div class="acts" role="group" aria-label={t("Wann war es?", "When was it?")}>
          {#each [[today, t("Heute", "Today")], [add(today, -1), t("Gestern", "Yesterday")]] as [d, w] (w)}<button type="button" class="chip" class:on={!other && at === d} aria-pressed={!other && at === d} onclick={() => ((day = d), (other = false))}>{w}</button>{/each}
          <button type="button" class="chip" class:on={other} aria-pressed={other} onclick={() => ((other = true), (day = ""))}>{t("Früher", "Earlier")}</button>
          {#if other}<input class="in" type="date" bind:value={day} max={today} aria-label={t("Tag des Unfalls", "Day of the accident")} />{/if}
        </div>
        {#if doing.fault}<Fault fault={doing.fault} small>{#if doing.fault.code === "noted-already"}<button type="button" class="b p" onclick={() => save(true)}>{t("Es war ein zweiter", "It was another one")}</button>{/if}</Fault>{/if}
      </form>
    {:else}
      <div class="stack">
        <p class="says">{t("Ist aufgeschrieben.", "It is written down.")} {out ? t("Den Eintrag sehen nur du und wer sich um Personal kümmert.", "The record is seen only by you and who looks after people.") : hurt ? t(`Was verletzt ist, sehen nur ${its}, du und wer sich um Personal kümmert.`, `What is hurt is seen only by ${its}, you and who looks after people.`) : t("Was verletzt ist, sehen nur du und wer sich um Personal kümmert.", "What is hurt is seen only by you and who looks after people.")}</p>
        <dl>{#each facts as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
        {#if open.length}<div class="ask"><Asks id={paper.id} asks={paper.asks} bind:skipped ondone={(p) => ((paper = p), ondone?.())} again={() => {}} /></div>{/if}
        {#if paper.says && (out || !open.length)}<p class="hint"><Icon name="info" size={16} /><span>{paper.says}</span></p>{/if}
      </div>
    {/if}
    {#snippet foot()}
      {#if !paper}
        <button class="b p l" form="hurt" disabled={doing.now || !words.trim() || (other && !day) || (out && !guest.trim())}>{doing.now ? t("Einen Moment", "One moment") : t("Aufschreiben", "Write it down")}</button>
        <button class="b q l" onclick={onclose}>{t("Doch nicht", "Not after all")}</button>
      {:else}
        <button class="b l" class:p={!open.length} onclick={() => (paper?.link ? (link = true) : onclose())}>{t("Fertig", "Done")}</button>
        {#if !out && !paper.away?.length}<button class="b q l" onclick={() => (sick = true)}>{hurt ? t(`${its} kann nicht arbeiten`, `${its} cannot work`) : t("Ich kann nicht arbeiten", "I cannot work")}</button>{/if}
      {/if}
    {/snippet}
  </Sheet>
{/if}

<style>
  .hint {
    display: flex;
    gap: 10px;
    color: var(--t2);
    line-height: 1.5;
  }
  .hint :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .hint a {
    color: var(--ink);
    font-weight: 600;
    text-decoration: underline;
  }
  .chip {
    min-height: 40px;
  }
  .acts .in {
    flex: 1 1 10rem;
    width: auto;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 18px;
  }
  dt {
    color: var(--t2);
  }
  dd {
    overflow-wrap: anywhere;
  }
  .ask {
    margin-top: 6px;
    padding-top: 18px;
    border-top: 1px solid var(--field);
  }
  @media (max-width: 45em) {
    .chip {
      min-height: 44px;
    }
  }
</style>
