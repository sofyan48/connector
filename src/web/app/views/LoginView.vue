<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppLogo from '@/components/AppLogo.vue'
import ThemeMenu from '@/components/ThemeMenu.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'
import { errorMessage } from '@/lib/api'
import { login, needsSetup, register, session } from '@/lib/session'
import { SOURCE_URL } from '@/lib/source'

const route = useRoute()
const router = useRouter()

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
    setup.value = await needsSetup()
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
    if (setup.value) await register(username.value, password.value)
    else await login(username.value, password.value, remember.value)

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
  <main class="bg-sidebar relative flex min-h-svh flex-col items-center justify-center gap-6 p-4">
    <div class="absolute top-4 right-4">
      <ThemeMenu />
    </div>
    <div class="flex items-center gap-3">
      <AppLogo class="size-10" />
      <span class="text-2xl font-semibold tracking-tight">Connector</span>
    </div>
    <Card class="w-full max-w-sm">
      <CardHeader>
        <CardTitle>
          <h1>{{ setup ? 'Create the admin account' : 'Log in' }}</h1>
        </CardTitle>
        <CardDescription>
          {{ setup ? 'This account manages the reverse proxy.' : 'Manage your reverse proxy.' }}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form @submit.prevent="submit">
          <FieldGroup>
            <Alert v-if="error" variant="destructive">
              <AlertDescription>{{ error }}</AlertDescription>
            </Alert>
            <Field>
              <FieldLabel for="username">Username</FieldLabel>
              <Input id="username" v-model="username" name="username" autocomplete="username" required autofocus />
            </Field>
            <Field>
              <FieldLabel for="password">Password</FieldLabel>
              <Input id="password" v-model="password" name="password" type="password" :autocomplete="setup ? 'new-password' : 'current-password'" required />
            </Field>
            <Field v-if="setup" :data-invalid="mismatch || undefined">
              <FieldLabel for="confirmation">Confirm password</FieldLabel>
              <Input id="confirmation" v-model="confirmation" type="password" autocomplete="new-password" :aria-invalid="mismatch || undefined" required />
              <FieldError v-if="mismatch">
                The passwords do not match.
              </FieldError>
            </Field>
            <Field v-else orientation="horizontal">
              <Checkbox id="remember" v-model="remember" />
              <FieldLabel for="remember">Remember me</FieldLabel>
            </Field>
            <Button type="submit" :disabled="pending">
              <Spinner v-if="pending" data-icon="inline-start" />
              {{ setup ? 'Create account' : 'Log in' }}
            </Button>
            <details v-if="!setup" class="text-muted-foreground text-sm">
              <summary class="cursor-pointer">Forgot your password?</summary>
              <p class="mt-2">
                On the server, stop Connector and run it once with <code>-reset_ac</code>. Then start it as usual and create the admin account again.
              </p>
            </details>
          </FieldGroup>
        </form>
      </CardContent>
    </Card>
    <p class="text-muted-foreground text-xs">
      Free software under the <a href="https://www.gnu.org/licenses/agpl-3.0.html" target="_blank" rel="noopener" class="underline">AGPL</a> ·
      <a :href="SOURCE_URL" target="_blank" rel="noopener" class="underline">Source code</a>
    </p>
  </main>
</template>
