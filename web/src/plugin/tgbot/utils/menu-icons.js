const defaultIcons = {
  Telegram: ['promotion', 'tgbot-telegram'],
  TelegramBots: ['chat-dot-round', 'tgbot-bot'],
  TelegramFiles: ['folder-opened', 'tgbot-files'],
  TelegramPublishing: ['position', 'tgbot-publish']
}

// Adapt the installed defaults when loading menus, preserving custom icon choices.
export function applyTelegramMenuIcon(menu) {
  const icons = defaultIcons[menu.name]
  if (icons && menu.meta?.icon === icons[0]) menu.meta.icon = icons[1]
}
