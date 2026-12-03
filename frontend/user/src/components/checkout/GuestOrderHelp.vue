<template>
  <section class="rounded-xl border bg-secondary/50 p-4 text-foreground">
    <p id="guest-order-password-help" class="text-sm font-semibold">{{ t('checkout.guestInstructions.title') }}</p>
    <p class="mt-1 text-sm text-muted-foreground">{{ t('checkout.guestInstructions.password') }}</p>
    <div class="mt-3 flex flex-wrap gap-2">
      <Button as-child variant="outline" class="h-11">
        <RouterLink to="/guest/orders">
          <ClipboardList class="h-4 w-4" aria-hidden="true" />
          {{ t('navbar.guestOrders') }}
        </RouterLink>
      </Button>
      <Button v-if="contact?.telegram" as-child variant="outline" class="h-11">
        <a :href="contact.telegram" target="_blank" rel="noopener noreferrer">
          <Headphones class="h-4 w-4" aria-hidden="true" />
          {{ t('footer.supportUrl') }} · Telegram
        </a>
      </Button>
      <Button v-if="contact?.whatsapp" as-child variant="outline" class="h-11">
        <a :href="contact.whatsapp" target="_blank" rel="noopener noreferrer">
          <Headphones class="h-4 w-4" aria-hidden="true" />
          {{ t('footer.supportUrl') }} · WhatsApp
        </a>
      </Button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { ClipboardList, Headphones } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Button } from '@/components/ui/button'
import { useFooterConfig } from '../../composables/useFooterConfig'

const { t } = useI18n()
const { contact } = useFooterConfig()
</script>
