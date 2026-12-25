export const ORDER_RECEIPT_COOKIE = 'arbah_order_receipt';

export interface OrderReceiptSession {
  orderNumber: string;
  accessToken: string;
}

export function serializeOrderReceiptCookie(
  payload: OrderReceiptSession,
  isSecure: boolean,
): string {
  const encoded = Buffer.from(JSON.stringify(payload), 'utf8').toString('base64url');
  const attrs = [
    `${ORDER_RECEIPT_COOKIE}=${encoded}`,
    'Path=/orders',
    'HttpOnly',
    'SameSite=Lax',
    'Max-Age=900',
  ];
  if (isSecure) {
    attrs.push('Secure');
  }
  return attrs.join('; ');
}

export function parseOrderReceiptCookie(rawValue: string | undefined): OrderReceiptSession | null {
  if (!rawValue) return null;
  try {
    const decoded = JSON.parse(Buffer.from(rawValue, 'base64url').toString('utf8')) as unknown;
    if (
      decoded &&
      typeof decoded === 'object' &&
      typeof (decoded as OrderReceiptSession).orderNumber === 'string' &&
      typeof (decoded as OrderReceiptSession).accessToken === 'string'
    ) {
      const orderNumber = (decoded as OrderReceiptSession).orderNumber.trim();
      const accessToken = (decoded as OrderReceiptSession).accessToken.trim();
      if (orderNumber && accessToken) {
        return { orderNumber, accessToken };
      }
    }
    return null;
  } catch {
    return null;
  }
}
