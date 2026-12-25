<script lang="ts">
  // A child did not stay. No questions, one press, and then only what helps.
  import { Doing, t } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Sheet from "@cell/app/Sheet.svelte";
  import { api, type Quiet } from "../../api.ts";
  import { iso, longDay } from "../../words.ts";
  let { person, name = "", mother = true, lead = "", onclose, ondone }: { person?: string; name?: string; mother?: boolean; lead?: string; onclose: () => void; ondone: () => void } = $props();
  let done = $state.raw<Quiet>(), said = $state(false), works = $state(false), home = $state(false);
  // No time by law, so it is up to them whether they can work now.
  const torn = $derived(!!done && !done.rest && !works && !name && !home);
  const doing = new Doing();
  const press = (o: { tellLead?: boolean; works?: boolean } = {}) =>
    doing.do(async () => {
      done = await api.childLost({ person, ...o });
      if (o.tellLead) said = true;
      if (o.works) works = true;
      ondone();
    }, true);
  const stay = () => doing.do(async () => (await api.saySick({ first: iso(new Date()) }), (home = true), ondone()), true);
</script>

<Sheet title={name ? t("Das ist sehr traurig", "That is very sad") : t("Es tut uns so leid", "We are so sorry")} {onclose}>
  <div class="stack" aria-live="polite">
    {#if !done}
      <p class="says">{name ? t(`Ich nehme still alles zurück, was vorbereitet war, damit nichts davon noch einmal bei ${name} ankommt. Steht ${name} eine Zeit zu Hause zu, trage ich sie gleich ein.`, `I quietly take back everything that was prepared, so that none of it reaches ${name} again. If ${name} has a right to time at home, I enter it at once.`) : t("Du musst nichts erklären. Ich nehme still alles zurück, was vorbereitet war, damit dich hier nichts mehr daran erinnert.", "You do not have to explain anything. I quietly take back everything that was prepared, so that nothing here reminds you of it.")}</p>
      {#if !name && mother}<p class="says">{t("Steht dir eine Zeit zu Hause zu, trage ich sie gleich ein. Wer sich hier um Personal kümmert, erfährt es und spricht dich nicht darauf an.", "If you have a right to time at home, I enter it at once. Who looks after people here hears of it and will not bring it up.")}</p>{/if}
    {:else}
      <p class="t-title">{home ? t("Bleib zu Hause.", "Stay at home.") : works ? t("In Ordnung.", "All right.") : done.rest ? (name ? t(`${name} ist bis zum ${longDay(done.rest)} zu Hause.`, `${name} is at home until ${longDay(done.rest)}.`) : t(`Du bist bis zum ${longDay(done.rest)} zu Hause.`, `You are at home until ${longDay(done.rest)}.`)) : t("Es ist alles zurückgenommen.", "Everything is taken back.")}</p>
      {#if home}<p class="says">{t("Ich habe nur gesagt, dass du nicht da bist. Deine Arztpraxis schreibt dich so lange krank, wie du es brauchst.", "I have only said that you are away. Your doctor signs you off for as long as you need.")}</p>
      {:else if works}<p class="says">{t("Wenn es doch zu viel wird, bleib zu Hause. Ein Wort genügt.", "If it gets too much after all, stay at home. A word is enough.")}</p>
      {:else if done.rest}<p class="says">{name ? t("Mit vollem Gehalt und ohne Krankschreibung. Bitte frag nicht nach, und sag es niemandem weiter.", "With full pay and without a doctor's note. Please do not ask about it, and do not pass it on.") : t("Mit vollem Gehalt und ohne Krankschreibung. Mehr ist nicht zu tun.", "With full pay and without a doctor's note. There is nothing else to do.")}</p>
      {:else if !name}<p class="says">{t("Wenn du jetzt nicht arbeiten kannst, bleib zu Hause. Niemand fragt, warum.", "If you cannot work now, stay at home. Nobody asks why.")}</p>{/if}
      {#if !name && lead && !said && !works}
        <p class="says">{done.leadKnew ? t(`${lead} wusste von dem Kind. Soll ich es sagen, damit niemand danach fragt?`, `${lead} knew of the child. Shall I say it, so that nobody asks?`) : t(`${lead} weiß von nichts. Wenn du möchtest, sage ich ein Wort, damit du deine Ruhe hast.`, `${lead} knows nothing. If you like, I say a word, so that you are left in peace.`)}</p>
        <div class="acts"><button class="b" disabled={doing.now} onclick={() => press({ tellLead: true })}>{t(`Sag es ${lead}`, `Tell ${lead}`)}</button></div>
      {:else if said}<p class="says">{t(`${lead} weiß Bescheid und fragt nicht nach.`, `${lead} knows and will not ask.`)}</p>{/if}
    {/if}
    {#if doing.fault}<Fault fault={doing.fault} small />{/if}
  </div>
  {#snippet foot()}
    {#if !done}
      <button class="b p l" disabled={doing.now} onclick={() => press()}>{name ? t("Alles zurücknehmen", "Take everything back") : t("Ja, bitte", "Yes, please")}</button>
      <button class="b q l" onclick={onclose}>{t("Zurück", "Back")}</button>
    {:else}
      {#if torn}<button class="b p l" disabled={doing.now} onclick={stay}>{t("Zu Hause bleiben", "Stay at home")}</button>{/if}
      <button class="b l" class:p={!torn} class:q={torn} onclick={onclose}>{t("Schließen", "Close")}</button>
      {#if done.rest && !name}<button class="b q l" disabled={doing.now} onclick={() => press({ works: true })}>{t("Ich möchte lieber arbeiten", "I would rather work")}</button>{/if}
    {/if}
  {/snippet}
</Sheet>
