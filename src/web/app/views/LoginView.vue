<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import wallpaper from '@/assets/wallpaper.svg'
import AppLogo from '@/components/AppLogo.vue'
import ThemeMenu from '@/components/ThemeMenu.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { errorMessage } from '@/lib/api'
import { SOURCE_URL } from '@/lib/source'
import { useSessionStore } from '@/stores/session'

const route = useRoute()
const router = useRouter()
const session = useSessionStore()

const setup = ref(false)
const username = ref('')
const password = ref('')
const confirmation = ref('')
const remember = ref(false)
const mismatch = ref(false)
const pending = ref(false)
const error = ref('')

onMounted(async () => {
  try {
    setup.value = await session.needsSetup()
  }
  catch (e) {
    error.value = errorMessage(e)
  }
})

async function submit() {
  error.value = ''
  mismatch.value = setup.value && password.value !== confirmation.value
  if (mismatch.value) return

  pending.value = true
  try {
    if (setup.value) await session.register(username.value, password.value)
    else await session.login(username.value, password.value, remember.value)

    if (session.authenticated) {
      const target = route.query.redirect
      // Only paths of this app
      await router.replace(typeof target === 'string' && /^\/(?!\/)/.test(target) ? target : '/')
    }
  }
  catch (e) {
    error.value = errorMessage(e)
  }
  finally {
    pending.value = false
  }
}
</script>

<template>
  <main class="bg-card grid min-h-svh lg:grid-cols-[9fr_11fr]">
    <div class="flex flex-col p-6 sm:p-8">
      <div class="flex items-center gap-2.5">
        <AppLogo class="size-8" />
        <span class="font-semibold tracking-tight">Connector</span>
        <div class="ml-auto">
          <ThemeMenu />
        </div>
      </div>
      <div class="m-auto w-full max-w-sm py-10">
        <header class="mb-8 text-center">
          <h1 class="text-3xl font-semibold tracking-tight">{{ setup ? 'Create the admin account' : 'Welcome back' }}</h1>
          <p class="text-muted-foreground mt-2">
            {{ setup ? 'This account manages the reverse proxy.' : 'Log in to manage your reverse proxy.' }}
          </p>
        </header>
      <form @submit.prevent="submit">
        <FieldGroup>
          <Alert v-if="error" variant="destructive">
            <AlertDescription>{{ error }}</AlertDescription>
          </Alert>
          <Field>
            <FieldLabel for="username">Username</FieldLabel>
            <Input id="username" class="h-11" v-model="username" name="username" autocomplete="username" required autofocus />
          </Field>
          <Field>
            <FieldLabel for="password">Password</FieldLabel>
            <Input id="password" class="h-11" v-model="password" name="password" type="password" :autocomplete="setup ? 'new-password' : 'current-password'" required />
          </Field>
          <Field v-if="setup" :data-invalid="mismatch || undefined">
            <FieldLabel for="confirmation">Confirm password</FieldLabel>
            <Input id="confirmation" class="h-11" v-model="confirmation" type="password" autocomplete="new-password" :aria-invalid="mismatch || undefined" required />
            <FieldError v-if="mismatch">
              The passwords do not match.
            </FieldError>
          </Field>
          <Field v-else orientation="horizontal">
            <Checkbox id="remember" v-model="remember" />
            <FieldLabel for="remember">Remember me</FieldLabel>
          </Field>
          <Button type="submit" class="h-11" :disabled="pending">
            <Spinner v-if="pending" data-icon="inline-start" />
            {{ setup ? 'Create account' : 'Log in' }}
          </Button>
          <details v-if="!setup" class="text-muted-foreground text-sm">
            <summary class="cursor-pointer">Forgot your password?</summary>
            <p class="mt-2">
              On the server, stop Connector and run it once with <code class="whitespace-nowrap">-reset_ac</code>. Then start it as usual and create the admin account again.
            </p>
          </details>
        </FieldGroup>
      </form>
      </div>
      <p class="text-muted-foreground text-center text-xs">
        Free software under the <a href="https://www.gnu.org/licenses/agpl-3.0.html" target="_blank" rel="noopener" class="underline">AGPL</a> ·
        <a :href="SOURCE_URL" target="_blank" rel="noopener" class="underline">Source code</a>
      </p>
    </div>
    <!-- The same picture as on the login page of Connector Auth -->
    <div class="ink relative hidden flex-col items-center justify-center overflow-hidden rounded-l-[4.5rem] lg:flex" aria-hidden="true">
      <img :src="wallpaper" alt="" class="absolute inset-0 size-full object-cover">
      <div class="relative flex items-center gap-4">
        <AppLogo class="size-20" />
        <span class="text-5xl font-medium tracking-tight">Connector</span>
      </div>
      <p class="relative mt-5 text-sm tracking-[0.2em] uppercase opacity-80">Reverse proxy</p>
    </div>
  </main>
</template>
