// Shared customer address payload (mirrors mobile customer_addresses_screen
// + customer_address_form_screen contracts).

export type CustomerAddress = {
  id: string;
  label: string;
  recipient_name: string;
  address_line1: string;
  locality: string;
  landmark?: string;
  city: string;
  state?: string;
  postal_code: string;
  contact_phone: string;
  locality_id?: string;
  is_default: boolean;
  latitude?: number | null;
  longitude?: number | null;
};

export type AddressFormValues = {
  label: string;
  recipient_name: string;
  address_line1: string;
  locality: string;
  landmark: string;
  city: string;
  state: string;
  postal_code: string;
  contact_phone: string;
  is_default: boolean;
};

export const emptyAddressForm: AddressFormValues = {
  label: 'Home',
  recipient_name: '',
  address_line1: '',
  locality: '',
  landmark: '',
  city: 'Jajpur',
  state: 'Odisha',
  postal_code: '',
  contact_phone: '',
  is_default: false,
};

export function addressToForm(a: CustomerAddress): AddressFormValues {
  return {
    label: a.label ?? 'Home',
    recipient_name: a.recipient_name ?? '',
    address_line1: a.address_line1 ?? '',
    locality: a.locality ?? '',
    landmark: a.landmark ?? '',
    city: a.city ?? '',
    state: a.state ?? 'Odisha',
    postal_code: a.postal_code ?? '',
    contact_phone: a.contact_phone ?? '',
    is_default: !!a.is_default,
  };
}
