// Разрешаем звук один раз при входе на табло. Для всех следующих роликов
// в режиме ТВ и аудиовопросов используем тот же элемент.
export const soundtrack = new Audio();
export const preferTv =
  new URLSearchParams(location.search).get('tv') === '1' ||
  /Web0S|webOS|NetCast|LG SmartTV/i.test(navigator.userAgent);

export function prepareScreen() {
  // 100 мс тишины PCM (8000 Гц, 8 бит).
  const header =
    'RIFF\x44\x03\0\0WAVEfmt \x10\0\0\0\x01\0\x01\0\x40\x1f\0\0\x40\x1f\0\0\x01\0\x08\0data\x20\x03\0\0';
  soundtrack.src = 'data:audio/wav;base64,' + btoa(header + '\x80'.repeat(800));
  void soundtrack.play().catch(() => {});
}
