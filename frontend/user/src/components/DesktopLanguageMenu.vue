<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <Button variant="ghost" size="sm" class="hidden lg:inline-flex gap-2 text-muted-foreground"
        :aria-label="t('navbar.selectLanguage')">
        <Languages class="w-4 h-4" />
        <span class="text-xs font-medium uppercase">{{ label }}</span>
      </Button>
    </PopoverTrigger>
    <PopoverContent align="end" class="w-40 p-2">
      <div class="px-2 pb-2 mb-2 border-b">
        <span class="text-xs text-muted-foreground px-2">{{ t('navbar.selectLanguage') }}</span>
      </div>
      <button v-for="lang in languages" :key="lang.code" @click="select(lang.code)"
        class="w-full text-left px-3 py-2.5 text-sm rounded-md transition-colors flex items-center justify-between hover:bg-accent hover:text-accent-foreground"
        :class="{ 'font-semibold text-foreground': locale === lang.code }">
        {{ lang.name }}
        <span v-if="locale === lang.code" class="w-1.5 h-1.5 rounded-full bg-foreground"></span>
      </button>
    </PopoverContent>
  </Popover>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Languages } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

defineProps<{ label: string; locale: string; languages: { code: string; name: string }[] }>()
const emit = defineEmits<{ select: [code: string] }>()
const { t } = useI18n()
const open = ref(true)

function select(code: string) {
  open.value = false
  emit('select', code)
}
</script>
