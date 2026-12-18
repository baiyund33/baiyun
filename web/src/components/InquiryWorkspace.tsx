import { useEffect, useRef } from 'react';
import { openInquiries, InquiryProduct } from '../inquiry/panel';

export function InquiryWorkspace({ product }: { product?: InquiryProduct }) {
  const host = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (host.current) return openInquiries(product, host.current);
  }, [product]);

  return <div ref={host} className="desktop-inquiry" />;
}
