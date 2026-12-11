import { createHmac } from 'node:crypto';

const { API_BASE, QA_OTP_RUN_ID: runId, QA_OTP_RUNNER_ID: runnerId, QA_OTP_RUNNER_SECRET: secret, QA_OTP_READER_URL: reader } = process.env;
if (!API_BASE || !runId || !runnerId || !secret || reader !== 'http://127.0.0.1:8090') throw new Error('Isolated QA configuration missing');
const identities = [['customer','+919999091001'],['merchant','+919999091002'],['rider','+919999091003'],['admin','+919999091004']];
const results = {};
async function api(path, options = {}) {
  return fetch(API_BASE + path, { ...options, signal: AbortSignal.timeout(10000) });
}
async function login(role, phone) {
  const requested = await api('/api/v1/auth/otp/request', { method:'POST', headers:{'content-type':'application/json'}, body:JSON.stringify({phone_e164:phone}) });
  results[role + '_request'] = requested.status;
  if (requested.status !== 202) return null;
  const data = (await requested.json()).data;
  if (!data?.challenge_id || !data?.expires_at || 'otp' in data || 'code' in data) throw new Error(role + ' challenge response invalid');
  const scope = {challenge_id:data.challenge_id, phone_e164:phone, purpose:'login', run_id:runId, expires_at:data.expires_at};
  const capability = createHmac('sha256', secret).update([runnerId,runId,data.challenge_id,phone,'login',data.expires_at].join('\0')).digest('hex');
  const headers = {'content-type':'application/json',authorization:'Bearer ' + capability,'x-qa-runner-id':runnerId};
  const read = await fetch(reader + '/v1/read', {method:'POST',headers,body:JSON.stringify(scope),signal:AbortSignal.timeout(5000)});
  results[role + '_private_reader'] = read.status;
  if (!read.ok) return null;
  const code = (await read.json()).code;
  if (!/^\d{6}$/.test(code)) throw new Error(role + ' reader payload invalid');
  const verified = await api('/api/v1/auth/otp/verify',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify({phone_e164:phone,otp_code:code,challenge_id:data.challenge_id})});
  results[role + '_verify'] = verified.status;
  if (verified.status !== 200) return null;
  const token = (await verified.json()).data?.access_token;
  if (!token) throw new Error(role + ' session missing');
  if (role === 'customer') {
    const replayReader = await fetch(reader + '/v1/read',{method:'POST',headers,body:JSON.stringify(scope),signal:AbortSignal.timeout(5000)});
    results.reader_replay = replayReader.status;
    const replayOtp = await api('/api/v1/auth/otp/verify',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify({phone_e164:phone,otp_code:code,challenge_id:data.challenge_id})});
    results.otp_replay = replayOtp.status;
  }
  return token;
}
try {
  results.public_categories = (await api('/api/v1/categories')).status;
  results.unauthenticated_admin = (await api('/api/v1/admin/stats')).status;
  const tokens = {};
  for (const [role, phone] of identities) {
    tokens[role] = await login(role, phone);
    if (!tokens[role]) throw new Error(role + ' login failed');
  }
  const get = async (role, path) => api(path, {headers:{authorization:'Bearer ' + tokens[role]}});
  results.customer_admin = (await get('customer','/api/v1/admin/stats')).status;
  results.admin_stats = (await get('admin','/api/v1/admin/stats')).status;
  const merchant = await get('merchant','/api/v1/merchant/businesses');
  results.merchant_businesses = merchant.status;
  results.merchant_fixture_visible = merchant.status === 200 && JSON.stringify(await merchant.json()).includes('b0910000-0000-4000-8000-000000000011');
  const customerMerchant = await get('customer','/api/v1/merchant/businesses');
  results.customer_merchant_status = customerMerchant.status;
  results.customer_sees_merchant_fixture = customerMerchant.status === 200 && JSON.stringify(await customerMerchant.json()).includes('b0910000-0000-4000-8000-000000000011');
  results.rider_application = (await get('rider','/api/v1/rider/application')).status;
  const pass = identities.every(([role]) => results[role+'_request'] === 202 && results[role+'_verify'] === 200) && results.public_categories === 200 && results.unauthenticated_admin === 401 && results.customer_admin === 403 && results.admin_stats === 200 && results.merchant_businesses === 200 && results.merchant_fixture_visible && !results.customer_sees_merchant_fixture && results.reader_replay === 404 && results.otp_replay === 401 && [200,404].includes(results.rider_application);
  console.log(JSON.stringify({pass,results}));
  process.exitCode = pass ? 0 : 1;
} catch (error) {
  console.log(JSON.stringify({pass:false,error:String(error.message || 'QA check failed'),results}));
  process.exitCode = 1;
}
