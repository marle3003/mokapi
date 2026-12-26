<script setup lang="ts">
import { provideLogRole, type LogRole } from '@/composables/log-role'

// Gives the logs below it their role in the frame of a service (see `LogRole`), none leaves them as they are outside of the
// frame. The role is read once: for another role the frame mounts the scope again (`key`).
const props = defineProps<{ role?: LogRole }>()

provideLogRole(props.role)
</script>

<template>
    <slot />
</template>
