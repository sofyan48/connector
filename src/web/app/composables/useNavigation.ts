import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { usePlugins } from '@/composables/usePlugins'
import { navigation } from '@/lib/navigation'
import { pluginIcon, pluginPath } from '@/lib/plugins'

/** The menu with the pages of enabled plugins, and where the user is in it */
export function useNavigation() {
  const route = useRoute()
  const { plugins } = usePlugins()

  const groups = computed(() => navigation.map((group) => {
    if (group.title !== 'Extensions') return group
    const pages = (plugins.value ?? []).filter(plugin => plugin.Enabled)
      .map(({ Spec }) => ({ title: Spec.name, icon: group.icon, image: pluginIcon(Spec.id), to: pluginPath(Spec.id) }))
    return { ...group, items: [...group.items, ...pages] }
  }))

  // The page itself, or the one that a subpage such as /hosts/example.com belongs to
  const activePath = computed(() => groups.value.flatMap(group => group.items.map(item => item.to))
    .filter(path => route.path === path || (path !== '/' && route.path.startsWith(`${path}/`)))
    .sort((a, b) => b.length - a.length)[0])
  const activeGroup = computed(() => groups.value.find(group => group.items.some(item => item.to === activePath.value)) ?? groups.value[0]!)

  return { groups, activePath, activeGroup }
}
