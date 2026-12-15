<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import { Spinner } from "$lib/components/ui/spinner";
  import { api } from "$lib/api/client";
  import { toast } from "$lib/stores/toast";
  import * as m from "$paraglide/messages";
  import Cake from "@lucide/svelte/icons/cake";
  import { getBirthdayWishSentMessage } from "./birthdayWish";

  // Sending calls Go directly from the browser: Go decides who may send a
  // wish, and only on the member's birthday (see
  // apps/api/internal/pings.Service.SendBirthdayWish).
  let { studentId }: { studentId: string } = $props();

  let sending = $state(false);

  async function sendBirthdayWish() {
    sending = true;
    try {
      const res = await api.POST("/members/{studentId}/birthday-wish", {
        params: { path: { studentId } },
      });
      if (res.error) {
        toast(
          res.response.status === 422
            ? m.members_birthdayWishUnavailable()
            : (res.error.detail ?? m.members_birthdayWishFailed()),
          "error",
        );
        return;
      }
      if (res.data.sent) {
        toast(getBirthdayWishSentMessage(), "success");
      } else {
        toast(m.members_birthdayWishAlreadySent(), "info");
      }
    } finally {
      sending = false;
    }
  }
</script>

<Button
  type="button"
  size="sm"
  variant="outline"
  disabled={sending}
  onclick={sendBirthdayWish}
>
  <Cake />
  {m.members_sendBirthdayWish()}
  {#if sending}<Spinner />{/if}
</Button>
