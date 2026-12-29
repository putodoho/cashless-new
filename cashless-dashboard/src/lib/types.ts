export type Role = 'admin' | 'supervisor' | 'recharge_operator' | 'seller' | 'organizer' | 'organizer_viewer';

export interface User { id: string; organizer_id: string | null; username: string; name: string; role: Role; active: boolean; free_pass?: boolean }
export type FeeType = 'percent' | 'fixed';
export interface Organizer {
  id: string; name: string; active: boolean; free_pass: boolean; commission_bp: number; refund_window_hours: number;
  fee_during_type: FeeType; fee_during_value: number; fee_after_type: FeeType; fee_after_value: number;
  payment_methods: EventMethod[] | null;
}
export interface Event {
  id: string; organizer_id: string; name: string; starts_at: string; ends_at: string;
  status: 'draft' | 'submitted' | 'active' | 'closed'; closed_at: string | null;
  review_note: string; commission_bp: number;
  max_recharge_cents: number; refund_window_hours: number;
  fee_during_type: FeeType; fee_during_value: number; fee_after_type: FeeType; fee_after_value: number;
  pin_threshold_cents: number; no_pin_daily_limit_cents: number;
  cancel_approval_cents: number; cancel_approval_minutes: number;
}
export interface Product { id: string; organizer_id: string; name: string; description: string; category: string; image_url: string; price_cents: number; active: boolean }
export interface Bar { id: string; organizer_id: string; event_id: string | null; name: string; active: boolean; terminals_wanted: number }
export interface BarProduct { product_id: string; name: string; category: string; catalog_price_cents: number; bar_price_cents: number | null; price_cents: number; active: boolean }
export interface Terminal { id: string; code: string; type: 'sales' | 'recharge'; organizer_id: string | null; bar_id: string | null; event_id: string | null; active: boolean; last_seen_at: string | null }
export interface Card { id: string; card_number: string; qr_code: string; nfc_uid: string | null; status: 'active' | 'blocked'; has_pin: boolean }
export interface PaymentMethod { id: string; name: string; requires_reference: boolean; active: boolean; is_cash: boolean }
export interface EventMethod { payment_method_id: string; for_recharge: boolean; for_refund: boolean }
export interface Transaction {
  id: string; type: 'recharge' | 'purchase' | 'refund' | 'reversal'; amount_cents: number; delta_cents: number;
  balance_after_cents: number; fee_cents: number; reference: string; identified_by: string; reason: string;
  reverses_id: string | null; reversed_by_id: string | null; created_at: string;
  operator_name?: string; terminal_code?: string; bar_name?: string; method_name?: string; card_last4?: string;
  items?: { product_id: string; product_name: string; quantity: number; unit_price_cents: number; total_cents: number }[];
}
export interface CashLine {
  payment_method_id: string; name: string; is_cash: boolean; opening_cents: number; recharged_cents: number;
  refunded_cents: number; reversed_cents: number; movements: number; expected_cents: number; counted_cents: number | null;
}
export interface CashSession {
  id: string; event_id: string; terminal_code: string; event_name: string; operator_name: string;
  opening_cents: number; opened_at: string; closed_at: string | null; closed_by: string | null; operator_id: string;
  closed_by_name: string; close_note: string; review_note: string; reviewed_by_name: string;
  missing_cents: number; extra_cents: number; lines?: CashLine[];
}
export interface CashOperator { id: string; name: string; sessions: number; open: number; missing_cents: number; extra_cents: number }
export interface CashList { cash_sessions: CashSession[]; total: number; operators: CashOperator[] }
export interface Group { id: string; name: string; count: number; amount_cents: number }
export interface Report {
  event: Event;
  summary: {
    recharges_cents: number; sales_cents: number; refund_paid_cents: number; refund_fees_cents: number;
    reversed_sales_cents: number; reversed_recharges_cents: number; wallets_cents: number; expired_cents: number;
    difference_cents: number; wallets_with_difference: number; commission_cents: number; organizer_cents: number; refund_deadline: string | null;
  };
  by_bar: Group[]; by_seller: Group[]; by_terminal: Group[]; by_product: Group[];
  by_payment_method: { id: string; name: string; recharged_cents: number; paid_out_cents: number; net_cents: number }[];
}
