// Loaded in the head, so the page starts in the right theme.
// Follows the system until the reader selects a theme with the button.
const root = document.documentElement
const icons = document.currentScript.src.replace('main.js', 'img/icons.svg')
const systemDark = matchMedia('(prefers-color-scheme: dark)')

function isDark() {
    const saved = localStorage.getItem('darkMode')
    return saved === null ? systemDark.matches : saved === 'enabled'
}
function applyTheme() {
    // The nginx converter only has a light theme
    if (!root.hasAttribute('data-light-only')) root.dataset.theme = isDark() ? 'dark' : 'light'
}
applyTheme()
systemDark.addEventListener('change', applyTheme)

function setMenu(open) {
    root.classList.toggle('menu-open', open)
    document.querySelector('.topbar button').setAttribute('aria-expanded', open)
}

function setUpTabs(tabs) {
    const buttons = [...tabs.querySelectorAll('[role=tab]')]
    const select = selected => buttons.forEach(button => {
        const on = button === selected
        button.setAttribute('aria-selected', on)
        button.tabIndex = on ? 0 : -1
        document.getElementById(button.getAttribute('aria-controls')).hidden = !on
    })
    buttons.forEach((button, index) => {
        button.addEventListener('click', () => select(button))
        button.addEventListener('keydown', event => {
            const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key]
            if (!step) return
            const next = buttons[(index + step + buttons.length) % buttons.length]
            select(next)
            next.focus()
        })
    })
}

function addCopyButton(pre) {
    const box = document.createElement('div')
    box.className = 'code'
    pre.replaceWith(box)
    const button = document.createElement('button')
    button.className = 'copy'
    button.type = 'button'
    const show = (icon, label) => {
        button.innerHTML = `<svg aria-hidden="true"><use href="${icons}#${icon}"/></svg>`
        button.setAttribute('aria-label', label)
    }
    show('copy', 'Copy code')
    button.addEventListener('click', async () => {
        await navigator.clipboard.writeText(pre.textContent.trim())
        show('check', 'Copied')
        setTimeout(show, 1500, 'copy', 'Copy code')
    })
    box.append(pre, button)
}

// The plugin docs are generated from Markdown and have no list of sections yet
function fillToc(toc) {
    const headings = [...document.querySelectorAll('article h2[id]')]
    if (headings.length < 2) return toc.remove()
    const list = document.createElement('ul')
    for (const heading of headings) {
        const link = document.createElement('a')
        link.href = '#' + encodeURIComponent(heading.id)
        link.textContent = heading.textContent
        const item = document.createElement('li')
        item.append(link)
        list.append(item)
    }
    toc.append(list)
}

function markSection(toc) {
    const links = [...toc.querySelectorAll('a')]
    const sections = links.map(link => document.getElementById(decodeURIComponent(link.hash.slice(1))))
    const update = () => {
        let current = sections.findLastIndex(section => section && section.getBoundingClientRect().top < 140)
        if (innerHeight + scrollY >= document.body.scrollHeight - 2 && scrollY > 0) current = links.length - 1
        links.forEach((link, index) => link.classList.toggle('here', index === current))
    }
    addEventListener('scroll', update, { passive: true })
    update()
}

addEventListener('DOMContentLoaded', () => {
    document.querySelector('.theme')?.addEventListener('click', () => {
        localStorage.setItem('darkMode', isDark() ? 'disabled' : 'enabled')
        applyTheme()
    })
    document.querySelector('.topbar button').addEventListener('click', () => setMenu(!root.classList.contains('menu-open')))
    document.addEventListener('keydown', event => event.key === 'Escape' && setMenu(false))
    document.addEventListener('click', event => {
        if (event.target === root || event.target === document.body || event.target.closest('main, .side nav a')) setMenu(false)
    })
    // Long menus: keep the current page in view, without moving the page itself
    const nav = document.querySelector('.side nav')
    const active = nav.querySelector('[aria-current=page]')
    if (active) nav.scrollTop = active.offsetTop - nav.offsetTop - nav.clientHeight / 2

    document.querySelectorAll('.tabs').forEach(setUpTabs)
    document.querySelectorAll('pre').forEach(addCopyButton)
    const toc = document.querySelector('.toc')
    if (toc && !toc.querySelector('ul')) fillToc(toc)
    if (toc?.isConnected) markSection(toc)
})
