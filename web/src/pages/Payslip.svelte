<script lang="ts">
  // One payslip, read where one is: on the phone too, without a file to look
  // for afterwards. The months beside it are one press away.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, fileURL, month, t, titled, type Me } from "@cell/app";
  import { api } from "../api.ts";
  import Sides from "../parts/Sides.svelte";
  import { longDay, part } from "../words.ts";
  let { me }: { me: Me } = $props();
  const id = part(1);
  const slip = data(() => api.getPayslip({ id }), []);
  const s = $derived(slip.value), mine = $derived(s?.person === me.more.id);
  titled(() => s && t(`Abrechnung ${month(s.month)}`, `Payslip ${month(s.month)}`));
  const others = data(async () => (s?.person ? (await api.listPayslips({ person: s.person })).slips : []), ["payslips"]);
  const at = $derived(others.value?.findIndex((x) => x.id === id) ?? -1);
  const older = $derived(at >= 0 ? others.value![at + 1] : undefined), newer = $derived(at > 0 ? others.value![at - 1] : undefined);
  const title = $derived(s ? t(`Abrechnung ${month(s.month)}`, `Payslip ${month(s.month)}`) : "");
</script>

<div class="page">
  {#if slip.fault}<Lost fault={slip.fault} again={slip.again} to="/" all={t("Zur Startseite", "To the start page")} />
  {:else if !s}<div class="wait tall"></div>
  {:else}
    <header class="head headrow">
      <div>
        <p class="eyebrow"><a class="lk" href={mine ? "/me" : `/people/${s.person}`}>{mine ? t("Meine Akte", "My file") : s.name}</a>, {t("Abrechnung", "payslip")}{s.again ? t(", berichtigt", ", corrected") : ""}</p>
        <h1 class="headline">{month(s.month)}</h1>
        {#if s.given}<p class="lead">{t(`Ausgeteilt am ${longDay(s.given.slice(0, 10))}${s.by ? ` von ${s.by}` : ""}.`, `Handed out on ${longDay(s.given.slice(0, 10))}${s.by ? ` by ${s.by}` : ""}.`)} {mine ? t("Nur du und wer sich bei euch um Personal kümmert können sie sehen.", "Only you and who looks after people here can see it.") : ""}</p>{/if}
      </div>
      <div class="acts">
        {#if older}<a class="b round" href="/payslips/{older.id}" aria-label={month(older.month)}><Icon name="back" size={14} /></a>{/if}
        {#if newer}<a class="b round" href="/payslips/{newer.id}" aria-label={month(newer.month)}><Icon name="arrow" size={14} /></a>{/if}
        <a class="b l" href={fileURL(+s.file)} target="_blank" rel="noreferrer">{t("PDF öffnen", "Open the PDF")}</a>
        <button class="b l" onclick={() => print()}>{t("Drucken", "Print")}</button>
      </div>
    </header>
    <article class="paper"><Sides {id} pages={s.pages} label={title} /></article>
  {/if}
</div>

<style>
  .tall {
    height: 720px;
  }
  .paper {
    width: min(100%, 860px);
    margin: 0 auto;
    border-radius: var(--r-md);
    box-shadow: var(--shadow-lg);
  }
  @media print {
    .head {
      display: none;
    }
    .paper {
      width: 100%;
      box-shadow: none;
    }
  }
</style>
