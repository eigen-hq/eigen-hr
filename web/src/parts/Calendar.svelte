<script lang="ts">
  // The way into one's own calendar, wherever one's shifts or days off stand.
  import Icon from "@cell/ui/Icon.svelte";
  import { t } from "@cell/app";
</script>

<a class="lk end" href="/settings#calendar"><Icon name="phone" size={14} />{t("In deinen Kalender", "Into your calendar")}</a>

<style>
  a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
