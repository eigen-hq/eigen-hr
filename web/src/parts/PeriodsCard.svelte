<script lang="ts">
  // How long what stays. Nobody sets anything here: the law does, and the app
  // deletes by itself every night.
  import Icon from "@cell/ui/Icon.svelte";
  import { data, t } from "@cell/app";
  import { api } from "../api.ts";
  const all = data(() => api.listPeriods({}));
</script>

<section class="card" id="periods">
  <h2 class="ct"><Icon name="clock" />{t("Wie lange was bleibt", "How long things stay")}</h2>
  <p class="says small">{t("Was niemand mehr braucht, lösche ich jede Nacht von selbst. Ihr müsst daran nicht denken.", "What nobody needs any more I delete by myself every night. You do not have to think of it.")}</p>
  <details class="gap"><summary>{t("Alle Fristen und warum", "Every period and why")}</summary>
    <dl>{#each all.value?.periods ?? [] as p (p.what)}<div><dt>{p.what}<small>{p.why}</small></dt><dd>{p.until}</dd></div>{/each}</dl>
  </details>
</section>

<style>
  .gap {
    margin-top: 14px;
  }
  dl > div {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 11em);
    gap: 4px 20px;
    padding: 12px 0;
    border-bottom: 1px solid var(--field);
  }
  dl > div:last-child {
    border-bottom: 0;
    padding-bottom: 0;
  }
  dt {
    font-weight: 500;
  }
  dd {
    color: var(--t2);
    text-align: right;
  }
  small {
    display: block;
    margin-top: 2px;
    color: var(--t2);
    font-size: var(--t-sm);
    font-weight: 400;
    line-height: 1.45;
  }
  @media (max-width: 480px) {
    dl > div {
      grid-template-columns: 1fr;
    }
    dd {
      order: -1;
      text-align: left;
      font-weight: 500;
    }
  }
</style>
