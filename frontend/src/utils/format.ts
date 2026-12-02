export const formatDateTime = (value: string | null): string => {
  if (!value) {
    return '—';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return date.toLocaleString('es-ES');
};

export const formatDuration = (start: string, end: string | null): string => {
  if (!end) {
    return '—';
  }

  const startMs = new Date(start).getTime();
  const endMs = new Date(end).getTime();
  if (Number.isNaN(startMs) || Number.isNaN(endMs)) {
    return '—';
  }

  const seconds = Math.max(0, Math.round((endMs - startMs) / 1000));
  if (seconds < 60) {
    return `${seconds} s`;
  }

  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return `${minutes} min ${rest} s`;
};

export const parseCredits = (val: string | number | undefined | null): number => {
  if (val === undefined || val === null) return 0;
  if (typeof val === 'number') return val;
  const parsed = Number.parseFloat(val);
  return Number.isNaN(parsed) ? 0 : parsed;
};

const trimTrailingZeros = (value: string): string => {
  if (!value.includes('.')) {
    return value;
  }
  let end = value.length;
  while (end > 0 && value[end - 1] === '0') {
    end -= 1;
  }
  if (end > 0 && value[end - 1] === '.') {
    end -= 1;
  }
  return value.slice(0, end);
};

export const formatCredits = (
  val: string | number | undefined | null,
  decimals = 4
): string => {
  const num = parseCredits(val);
  if (num === 0) return '0';
  const capped = Math.min(decimals, 2);
  return trimTrailingZeros(num.toFixed(capped)).replace('.', ',');
};

export const formatCreditDecimal = (val: string): string => {
  return trimTrailingZeros(val).replace('.', ',');
};

export const translateOrderStatus = (status: string): string => {
  switch (status) {
    case 'PENDING':
      return 'Abierta';
    case 'PARTIALLY_FILLED':
      return 'Parcial';
    case 'FILLED':
      return 'Completada';
    case 'CANCELLED':
      return 'Cancelada';
    default:
      return status;
  }
};
