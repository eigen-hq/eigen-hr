<script lang="ts">
  // One payslip, read where one is: on the phone too, without a file to look
  // for afterwards. The months beside it are one press away.
  import Lost from "../parts/Lost.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { data, fileURL, month, t, titled, type Me } from "@cell/app";
  import { api } from "../api.ts";
  import Sides from "../parts/Sides.svelte";
  import { longDay, monthName, part } from "../words.ts";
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
    {#if s.says && s.lines?.length}
      <section class="card told">
        <p class="says">{s.says}</p>
        {#if s.changed?.length}
          <details>
            <summary>{t("Was anders ist", "What is different")}</summary>
            <table lang="de">
              <thead lang={t("de", "en")}><tr><th scope="col"><span class="vh">{t("Zeile", "Line")}</span></th><th scope="col">{s.before === s.month ? t("Vorher", "Before") : monthName(s.before!)}</th><th scope="col">{s.before === s.month ? t("Jetzt", "Now") : monthName(s.month)}</th></tr></thead>
              <tbody>{#each s.changed as c (c.words)}<tr><th scope="row">{c.words}</th><td>{c.was ?? ""}</td><td>{c.says ?? ""}</td></tr>{/each}</tbody>
            </table>
          </details>
        {/if}
      </section>
    {/if}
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
  .told {
    display: grid;
    gap: 10px;
    width: min(100%, 860px);
    margin: 0 auto;
  }
  .told table {
    width: 100%;
    margin-top: 10px;
    border-collapse: collapse;
    font-size: var(--t-sm);
  }
  .told th,
  .told td {
    padding: 6px 0 6px 12px;
    font-weight: 400;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .told th:first-child {
    padding-left: 0;
    text-align: left;
    hyphens: auto;
    overflow-wrap: anywhere;
  }
  .told thead th,
  .told td:nth-child(2) {
    color: var(--t2);
  }
  @media print {
    .head,
    .told {
      display: none;
    }
    .paper {
      width: 100%;
      box-shadow: none;
    }
  }
</style>
