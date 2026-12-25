<script lang="ts">
  // The way into the calendar of one's own phone, wherever one's shifts or
  // days off stand.
  import Icon from "@cell/ui/Icon.svelte";
  import { at, go, t } from "@cell/app";
  import CalendarSheet from "./CalendarSheet.svelte";
  let pressed = $state(false);
  const asked = $derived(!!at.query.get("calendar"));
  // Asked for by a link: it goes from the address again, so a reload stays here.
  const close = () => ((pressed = false), asked && go(at.path, true));
</script>

<button class="lk end" onclick={() => (pressed = true)}><Icon name="phone" size={14} />{t("In deinen Kalender", "Into your calendar")}</button>
{#if pressed || asked}<CalendarSheet onclose={close} />{/if}

<style>
  button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
</style>
