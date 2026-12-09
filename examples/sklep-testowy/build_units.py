"""Builds internal/store/pattern/units-sklep-testowy.json, the model of the test shop ("Sklep testowy") for the scenario map (src/ScenarioMapPage.jsx).

The model is an ordinary model by services (get_units / put_units) with the fields the scenario map reads:

- a service has c4 (person, ext or cont), sys (the system boundary a container belongs to) and parts, its
  components and tables {id, n, k: comp|table, d, file, api, sql, test};
- the root names the systems: systems [{id, n, d}];
- a scenario has steps [{a, b, l, k: call|ret|async|self, d, http, sql, err, test}] where a and b are a service or
  service/part, frames [{t: alt|opt|bg, c, a, b}] over the numbers of the steps (1-based, inclusive), and g, the
  group the scenario picker lists it under.

The texts are the example's content, in Polish like the rest of the user's data. Run: python3 build_units.py
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
# The model is the pattern of every System: the server embeds it (get_units_example, internal/store/unitexample.go)
# and the Go and frontend tests check the rules on it, so it lives in the code, not only in a project of a database.
OUT = os.path.join(HERE, '..', '..', 'internal', 'store', 'pattern', 'units-sklep-testowy.json')
# The logic generated from the @logic annotations in kod/ (docs/logic-from-annotations.md):
#   go run ./cmd/tenetmap-logic gen --root examples/sklep-testowy/kod --model internal/store/pattern/units-sklep-testowy.json \
#     --out examples/sklep-testowy/logic.json
# Its scenarios take the place of the logic written by hand below, and the lines of its functions the lines of their
# methods on the code level.
GENERATED = os.path.join(HERE, 'logic.json')
generated = {'scenarios': {}, 'symbols': {}}
if os.path.exists(GENERATED):
    with open(GENERATED, encoding='utf-8') as f:
        generated = json.load(f)


def svc(id, n, c4, tech, d, x, y, k='usluga', sys=None, parts=(), w=260, h=110):
    # x, y, w and h were the places of a manual layout; the scenario map lays the model out by itself (layout auto),
    # so the model leaves them out, as put_units asks.
    s = {'id': id, 'n': n, 'k': k, 'c4': c4, 'tech': tech, 'd': d, 'as': [], 'procs': []}
    if sys:
        s['sys'] = sys
    if parts:
        s['parts'] = list(parts)
    return s


def comp(id, n, d, file=None, api=None, test=None, code=(), links=()):
    p = {'id': id, 'n': n, 'k': 'comp', 'd': d}
    if code:
        p['code'] = list(code)
    if links:
        p['links'] = [{'a': a, 'b': b, 'k': k} for a, b, k in links]
    if file:
        p['file'] = file
    if api:
        p['api'] = api
    if test:
        p['test'] = test
    return p


def table(id, n, d, sql, cols=()):
    t = {'id': id, 'n': n, 'k': 'table', 'd': d, 'sql': sql, 'file': 'db/migrations/' + id + '.sql'}
    if cols:
        t['cols'] = list(cols)
    return t


# The code level (the fourth level of C4), for the components the orders go through: classes (class), interfaces
# (iface), functions (func) and entities (entity) with their methods (m), and the columns of the tables (cols).
def code(id, k, d, line, m=(), file=None):
    # The lines come from the code when kod/ has it (defs of `gen --model`: every class, function and method, with
    # @logic or without); the numbers given here stand for the code the example only describes.
    defs = generated.get('defs', {})
    c = {'id': id, 'n': id, 'k': k, 'd': d, 'line': defs.get(id, {}).get('line', line)}
    if m:
        c['m'] = [{'n': n, 'sig': sig, 'line': defs.get(id if n == id else id + '.' + n,
                                                          generated['symbols'].get(id + '.' + n, {})).get('line', ln)}
                  for n, sig, ln in m]
    if file:
        c['file'] = file
    return c


def col(n, t, pk=False, fk=None):
    c = {'n': n, 't': t}
    if pk:
        c['pk'] = True
    if fk:
        c['fk'] = fk
    return c


def step(a, b, l, k='call', d='', http=None, sql=None, err=None, test=None, af=None, bf=None):
    # af / bf: the code at the ends on the code level, 'Class.method' or 'function' inside the component a / b.
    s = {'a': a, 'b': b, 'l': l, 'k': k, 'd': d}
    for key, value in (('http', http), ('sql', sql), ('err', err), ('test', test), ('af', af), ('bf', bf)):
        if value:
            s[key] = value
    return s


def ret(a, b, l, d='', http=None, err=None, af=None, bf=None):
    return step(a, b, l, 'ret', d, http=http, err=err, af=af, bf=bf)


services = [
    svc('klient', 'Klient', 'person', 'Osoba', 'Kupuje w sklepie: zakłada konto, zbiera koszyk, płaci i śledzi zamówienia.',
        60, 0, k='zewn'),
    svc('obsluga', 'Obsługa sklepu', 'person', 'Osoba', 'Pracownik sklepu: przegląda zamówienia, nadaje paczki, '
        'odpowiada klientom.', 820, 0, k='zewn'),
    svc('web', 'Sklep web', 'cont', 'React, SPA', 'Strona sklepu w przeglądarce klienta.', 60, 210, sys='sklep', parts=[
        comp('rejestracja', 'RegisterPage', 'Formularz zakładania konta z walidacją adresu i hasła.',
             'web/src/pages/RegisterPage.tsx', test='web/src/pages/RegisterPage.test.tsx'),
        comp('logowanie', 'LoginPage', 'Logowanie e-mailem i hasłem, obsługa błędnych danych.', 'web/src/pages/LoginPage.tsx'),
        comp('konto', 'AccountPage', 'Ustawienia konta i usunięcie konta.', 'web/src/pages/AccountPage.tsx'),
        comp('koszyk', 'CartPage', 'Koszyk z listą pozycji i sumą.', 'web/src/pages/CartPage.tsx',
             test='web/src/pages/CartPage.test.tsx'),
        comp('kasa', 'CheckoutPage', 'Adres, sposób dostawy i przejście do płatności.', 'web/src/pages/CheckoutPage.tsx',
             code=[code('CheckoutPage', 'func', 'Strona kasy: formularz adresu i dostawy, zamówienie, przejście do bramki.',
                        13, m=[('CheckoutPage', 'CheckoutPage(): JSX.Element', 13),
                               ('submit', 'submit(e: FormEvent): Promise<void>', 19)])]),
        comp('zamowienia', 'OrdersPage', 'Historia zamówień klienta, edycja i anulowanie.', 'web/src/pages/OrdersPage.tsx'),
        comp('klient-api', 'apiClient', 'Wspólny klient HTTP: dokleja token sesji, zamienia błędy na komunikaty.',
             'web/src/api/client.ts', code=[
                 code('createOrder', 'func', 'POST /orders z tokenem sesji; odpowiedź błędu zamienia na ApiError.', 19,
                      m=[('createOrder', 'createOrder(body: NewOrder): Promise<Created>', 19)])]),
    ]),
    svc('panel', 'Panel obsługi', 'cont', 'React, SPA', 'Aplikacja wewnętrzna dla obsługi sklepu.', 820, 210, sys='sklep',
        parts=[
            comp('lista', 'OrdersAdminPage', 'Lista zamówień do wysłania z filtrami.', 'admin/src/pages/OrdersAdminPage.tsx'),
            comp('wysylka', 'ShippingForm', 'Formularz nadania paczki: wymiary, waga, kurier.', 'admin/src/pages/ShippingForm.tsx'),
        ]),
    svc('api', 'API sklepu', 'cont', 'Go, REST', 'Jedyne wejście do danych sklepu: konta, koszyki, zamówienia, płatności.',
        440, 400, sys='sklep', parts=[
            comp('auth-ctl', 'AuthController', 'POST /auth/register, /auth/login, /auth/logout.', 'api/http/auth.go',
                 api='POST /auth/*', test='api/http/auth_test.go'),
            comp('konto-ctl', 'AccountController', 'DELETE /account.', 'api/http/account.go', api='DELETE /account'),
            comp('koszyk-ctl', 'CartController', 'POST /cart/items, GET /cart.', 'api/http/cart.go', api='/cart'),
            comp('zam-ctl', 'OrderController', 'POST /orders, PATCH /orders/{id}, POST /orders/{id}/cancel, '
                 'POST /orders/{id}/shipment.', 'api/http/orders.go', api='/orders', test='api/http/orders_test.go', code=[
                     code('OrderHandler', 'class', 'Obsługa żądań /orders: dekoduje, woła usługę, koduje odpowiedź.', 18, m=[
                         ('Create', 'Create(w http.ResponseWriter, r *http.Request)', 31),
                         ('Update', 'Update(w http.ResponseWriter, r *http.Request)', 64),
                         ('Cancel', 'Cancel(w http.ResponseWriter, r *http.Request)', 92)]),
                     code('decodeOrder', 'func', 'Czyta i sprawdza ciało POST /orders.', 120,
                          m=[('decodeOrder', 'decodeOrder(r *http.Request) (NewOrder, error)', 120)]),
                     code('writeError', 'func', 'Zamienia błędy usługi na kody HTTP (422, 409, 502).', 141,
                          m=[('writeError', 'writeError(w http.ResponseWriter, err error)', 141)]),
                 ], links=[('OrderHandler', 'decodeOrder', 'calls'), ('OrderHandler', 'writeError', 'calls')]),
            comp('webhook-ctl', 'PaymentWebhook', 'POST /payments/webhook: przyjmuje zdarzenia bramki, sprawdza podpis.',
                 'api/http/webhook.go', api='POST /payments/webhook', test='api/http/webhook_test.go', code=[
                     code('WebhookHandler', 'class', 'Przyjmuje zdarzenia bramki płatności.', 15,
                          m=[('ServeHTTP', 'ServeHTTP(w http.ResponseWriter, r *http.Request)', 22)]),
                     code('verifySignature', 'func', 'HMAC-SHA256 ciała z nagłówka X-Signature, okno 5 minut.', 58,
                          m=[('verifySignature', 'verifySignature(body []byte, header string) error', 58)]),
                 ], links=[('WebhookHandler', 'verifySignature', 'calls')]),
            comp('auth-svc', 'AuthService', 'Hasła (argon2), sesje, tokeny.', 'api/auth/service.go'),
            comp('koszyk-svc', 'CartService', 'Reguły koszyka: dostępność, limity, ceny.', 'api/cart/service.go'),
            comp('zam-svc', 'OrderService', 'Stany zamówienia: nowe → opłacone → wysłane, edycja i anulowanie.',
                 'api/orders/service.go', test='api/orders/service_test.go', code=[
                     code('Orders', 'iface', 'Co kontroler może zrobić z zamówieniem.', 12,
                          m=[('Create', 'Create(ctx, user UserID, in NewOrder) (Order, PaymentLink, error)', 13),
                             ('Update', 'Update(ctx, id OrderID, in Change, version int) (Order, error)', 14),
                             ('Cancel', 'Cancel(ctx, id OrderID) error', 15)]),
                     code('OrderService', 'class', 'Reguły i stany zamówienia.', 24, m=[
                         ('Create', 'Create(ctx, user UserID, in NewOrder) (Order, PaymentLink, error)', 40),
                         ('Update', 'Update(ctx, id OrderID, in Change, version int) (Order, error)', 88),
                         ('Cancel', 'Cancel(ctx, id OrderID) error', 121)]),
                     code('Order', 'entity', 'Zamówienie: pozycje, adres, stan, wersja.', 8, file='api/orders/order.go',
                          m=[('Total', 'Total() Money', 31), ('CanChange', 'CanChange() bool', 39)]),
                 ], links=[('OrderService', 'Orders', 'implements'), ('OrderService', 'Order', 'uses')]),
            comp('plat-svc', 'PaymentService', 'Rozmowa z bramką płatności, zwroty.', 'api/payments/service.go', code=[
                code('PaymentService', 'class', 'Płatności zamówień: start, potwierdzenie z webhooka, zwrot.', 20, m=[
                    ('Start', 'Start(ctx, o Order) (PaymentLink, error)', 33),
                    ('Handle', 'Handle(ctx, ev Event) error', 71),
                    ('Refund', 'Refund(ctx, id OrderID) error', 104)]),
                code('Gateway', 'iface', 'Bramka płatności widziana przez usługę.', 10,
                     m=[('CreatePayment', 'CreatePayment(ctx, amount Money, returnURL string) (Payment, error)', 11)]),
                code('PayClient', 'class', 'Klient HTTP bramki z limitem 10 s.', 12, file='api/payments/client.go',
                     m=[('CreatePayment', 'CreatePayment(ctx, amount Money, returnURL string) (Payment, error)', 25)]),
            ], links=[('PaymentService', 'Gateway', 'uses'), ('PayClient', 'Gateway', 'implements')]),
            comp('repo', 'Repository', 'Zapytania SQL do bazy, transakcje.', 'api/store/repository.go', code=[
                code('Repository', 'class', 'Zapytania SQL do bazy sklepu.', 16, m=[
                    ('LoadCart', 'LoadCart(ctx, user UserID) ([]Item, error)', 30),
                    ('LoadOrder', 'LoadOrder(ctx, id OrderID) (Order, error)', 44),
                    ('InsertOrder', 'InsertOrder(ctx, tx Tx, o Order) (OrderID, error)', 52),
                    ('UpdateOrder', 'UpdateOrder(ctx, o Order, version int) (bool, error)', 66),
                    ('InsertPayment', 'InsertPayment(ctx, p Payment) error', 81),
                    ('MarkPaid', 'MarkPaid(ctx, providerID string) (bool, error)', 98)]),
                code('withTx', 'func', 'Jedna transakcja z ponowieniem przy konflikcie.', 140,
                     m=[('withTx', 'withTx(ctx, fn func(Tx) error) error', 140)]),
            ], links=[('Repository', 'withTx', 'calls')]),
            comp('zdarzenia', 'EventPublisher', 'Publikuje zdarzenia domenowe do kolejki (outbox).', 'api/events/publisher.go'),
        ]),
    svc('cache', 'Cache sesji', 'cont', 'Redis', 'Sesje zalogowanych klientów i limity prób logowania.', 60, 400, sys='sklep',
        k='baza'),
    svc('db', 'Baza danych', 'cont', 'PostgreSQL', 'Konta, koszyki, zamówienia i płatności.', 60, 590, sys='sklep', k='baza',
        parts=[
            table('users', 'users', 'Konta klientów.', 'id, email UNIQUE, password_hash, deleted_at'),
            table('carts', 'carts', 'Koszyki z pozycjami.', 'id, user_id, items JSONB, updated_at', cols=[
                col('id', 'bigint', pk=True), col('user_id', 'bigint', fk='users.id'), col('items', 'jsonb'),
                col('updated_at', 'timestamptz')]),
            table('orders', 'orders', 'Zamówienia i ich stan.', 'id, user_id, status, total, address, version', cols=[
                col('id', 'bigint', pk=True), col('user_id', 'bigint', fk='users.id'), col('status', 'text'),
                col('total', 'numeric(10,2)'), col('address', 'jsonb'), col('version', 'int')]),
            table('order_items', 'order_items', 'Pozycje zamówień.', 'order_id, product_id, qty, price', cols=[
                col('order_id', 'bigint', pk=True, fk='orders.id'), col('product_id', 'bigint', pk=True),
                col('qty', 'int'), col('price', 'numeric(10,2)')]),
            table('payments', 'payments', 'Płatności i zwroty.', 'id, order_id, provider_id UNIQUE, status, amount', cols=[
                col('id', 'bigint', pk=True), col('order_id', 'bigint', fk='orders.id'), col('provider_id', 'text UNIQUE'),
                col('status', 'text'), col('amount', 'numeric(10,2)')]),
            table('outbox', 'outbox', 'Zdarzenia do wysłania w tej samej transakcji.', 'id, topic, payload, sent_at', cols=[
                col('id', 'bigint', pk=True), col('topic', 'text'), col('payload', 'jsonb'), col('sent_at', 'timestamptz')]),
        ]),
    svc('kolejka', 'Kolejka zdarzeń', 'cont', 'RabbitMQ', 'Zdarzenia zamówień dla procesów w tle.', 440, 590, sys='sklep',
        k='baza', parts=[
            comp('topic', 'order-events', 'Temat zdarzeń: OrderPaid, OrderCancelled, OrderShipped, AccountDeleted.'),
        ]),
    svc('worker', 'Worker zamówień', 'cont', 'Go, proces w tle', 'Wysyła e-maile, zamawia kuriera, robi zwroty.',
        820, 590, sys='sklep', parts=[
            comp('konsument', 'OrderEventsConsumer', 'Czyta order-events i rozdziela zdarzenia.', 'worker/consumer.go',
                 test='worker/consumer_test.go'),
            comp('mailer', 'MailSender', 'Szablony i wysyłka e-maili.', 'worker/mail.go'),
            comp('kurier-svc', 'ShippingService', 'Zamawia odbiór paczki u kuriera.', 'worker/shipping.go'),
        ]),
    svc('platnosci', 'Bramka płatności', 'ext', 'System zewnętrzny', 'Przyjmuje płatności kartą i BLIK, wysyła webhooki.',
        1240, 400, k='zewn'),
    svc('email', 'Dostawca e-mail', 'ext', 'System zewnętrzny', 'Wysyła e-maile transakcyjne.', 1240, 590, k='zewn'),
    svc('kurier', 'Kurier', 'ext', 'System zewnętrzny', 'API przewoźnika: odbiór paczki i numer przesyłki.', 1240, 760,
        k='zewn'),
]

K, O = 'klient', 'obsluga'
W = lambda p: 'web/' + p
A = lambda p: 'api/' + p
D = lambda p: 'db/' + p
R = lambda p: 'worker/' + p
Q = 'kolejka/topic'

scenarios = []


GROUPS = {'rejestracja': 'Użytkownicy', 'logowanie': 'Użytkownicy', 'usuniecie-konta': 'Użytkownicy', 'koszyk': 'Koszyk',
          'zamowienie': 'Zamówienia', 'platnosc': 'Zamówienia', 'edycja': 'Zamówienia', 'anulowanie': 'Zamówienia',
          'wysylka': 'Obsługa'}


# The logic of three scenarios in the code (the view Logic on the code level): an activity diagram with a lane for
# each class or function, the nodes in the order of the code, each with its line (line), its text (code) and the steps
# of the scenario it belongs to (s, numbers in the whole scenario). See src/scenarioLogic.mjs.
def act(lane, l, line=None, code=None, s=(), file=None, k='act', to=None):
    n = {'t': k, 'in': lane, 'l': l}
    if to:
        n['to'] = to
    if line:
        n['line'] = line
    if code:
        n['code'] = code
    if file:
        n['file'] = file
    if s:
        n['s'] = list(s)
    return n


def call(lane, l, to, line=None, code=None, s=(), file=None):
    return act(lane, l, line, code, s, file, 'call', to)


def end(lane, l, k='ok', line=None, code=None, s=(), file=None):
    n = act(lane, l, line, code, s, file, 'end')
    n['k'] = k
    return n


def when(lane, c, *br, line=None, code=None, s=(), file=None):
    n = {'t': 'if', 'in': lane, 'c': c, 'br': list(br)}
    for key, value in (('line', line), ('code', code), ('file', file)):
        if value:
            n[key] = value
    if s:
        n['s'] = list(s)
    return n


def br(g, *do, v=None):
    b = {'g': g, 'do': list(do)}
    if v:
        b['v'] = v
    return b


def region(t, lane, c, *do, line=None, code=None, file=None, join=None):
    n = {'t': t, 'in': lane, 'c': c, 'do': list(do)} if t != 'fork' else {'t': t, 'in': lane, 'c': c, 'br': list(do)}
    for key, value in (('line', line), ('code', code), ('file', file)):
        if value:
            n[key] = value
    if join is not None:
        n['join'] = join
    return n


H, S, RP, P, PC = 'h', 's', 'r', 'p', 'pc'  # the lanes of the logic; K, O and the rest above stay the ends of the steps
ORDERS_LANES = [
    {'id': H, 'el': 'api/zam-ctl#OrderHandler'}, {'id': S, 'el': 'api/zam-svc#OrderService'},
    {'id': RP, 'el': 'api/repo#Repository'}, {'id': P, 'el': 'api/plat-svc#PaymentService'},
    {'id': PC, 'el': 'api/plat-svc#PayClient'},
]

LOGIC_ZAMOWIENIE = {'lanes': ORDERS_LANES, 'nodes': [
    act(H, 'Odczytaj i sprawdź ciało', 32, 'in, err := decodeOrder(r)', s=[4]),
    when(H, 'ciało poprawne?', br('tak'), br('nie', end(H, '400 Bad Request', 'err', 34, 'writeError(w, err); return')),
         line=33, code='if err != nil {'),
    call(H, 'Utwórz zamówienie', 'OrderService.Create', 37, 'order, link, err := h.svc.Create(r.Context(), user, in)', s=[5]),
    call(S, 'Wczytaj koszyk', 'Repository.LoadCart', 41, 'items, err := s.repo.LoadCart(ctx, user)', s=[6]),
    act(RP, 'SELECT items FROM carts', 31, 'err := r.db.QueryRow(ctx, selectCart, user).Scan(&items)', s=[7, 8],
        file='api/store/repository.go'),
    when(S, 'koszyk pusty?', br('nie'), br('tak',
         act(S, 'return ErrEmptyCart', 46, 'return Order{}, PaymentLink{}, ErrEmptyCart', s=[20]),
         act(H, 'writeError → 422', 39, 'writeError(w, err) // ErrEmptyCart → 422', s=[21]),
         end(H, '422 empty_cart', 'err', 40, 'return', s=[22]), v='Pusty koszyk'),
         line=45, code='if len(items) == 0 {'),
    act(S, 'Nowe zamówienie', 48, 'o := NewOrder(user, in.Address, in.Delivery)'),
    region('loop', S, 'dla każdej pozycji koszyka',
           when(S, 'towar dostępny?', br('tak'), br('nie',
                act(S, 'return ErrOutOfStock', 51, 'return Order{}, PaymentLink{}, OutOfStock(it.ProductID)', s=[27]),
                act(H, 'writeError → 409', 39, 'writeError(w, err) // ErrOutOfStock → 409', s=[28]),
                end(H, '409 out_of_stock', 'err', 40, 'return', s=[29]), v='Brak towaru'),
                line=50, code='if it.Stock < it.Qty {'),
           act(S, 'Dodaj pozycję', 53, 'o.Add(it.ProductID, it.Qty, it.Price)'),
           line=49, code='for _, it := range items {'),
    region('tx', S, 'transakcja: withTx',
           call(S, 'Zapisz zamówienie', 'Repository.InsertOrder', 57, 'o.ID, err = s.repo.InsertOrder(ctx, tx, o)', s=[9]),
           act(RP, 'INSERT orders', 54, 'err := tx.QueryRow(ctx, insertOrder, o.User, o.Total(), o.Address).Scan(&id)', s=[10]),
           act(RP, 'INSERT order_items', 60, '_, err = tx.CopyFrom(ctx, orderItems, o.Items)', s=[11]),
           act(RP, 'DELETE carts', 63, '_, err = tx.Exec(ctx, deleteCart, o.User)', s=[12]),
           line=56, code='err = withTx(ctx, func(tx Tx) error {'),
    call(S, 'Rozpocznij płatność', 'PaymentService.Start', 62, 'link, err := s.pay.Start(ctx, o)', s=[13]),
    call(P, 'Utwórz płatność w bramce', 'PayClient.CreatePayment', 36,
         'p, err := s.gw.CreatePayment(ctx, o.Total(), returnURL(o))', s=[14], file='api/payments/service.go'),
    act(PC, 'POST /v1/payments, limit 10 s', 27, 'resp, err := c.http.Do(req.WithContext(ctx)) // timeout 10 s', s=[14]),
    when(PC, 'odpowiedź w 10 s?', br('tak'), br('nie',
         act(P, 'status = payment_failed', 40, 's.repo.SetStatus(ctx, o.ID, StatusPaymentFailed)', s=[23, 24],
             file='api/payments/service.go'),
         act(H, 'writeError → 502', 39, 'writeError(w, err) // ErrGateway → 502', s=[25]),
         end(H, '502 payment_unavailable', 'err', 40, 'return', s=[26]), v='Bramka nie odpowiada'),
         line=29, code='if errors.Is(err, context.DeadlineExceeded) {', s=[15]),
    call(P, 'Zapisz płatność', 'Repository.InsertPayment', 44, 'err = s.repo.InsertPayment(ctx, Pending(o, p))',
         s=[16], file='api/payments/service.go'),
    act(RP, 'INSERT payments', 83, '_, err := r.db.Exec(ctx, insertPayment, p.Order, p.ProviderID, p.Amount)', s=[17]),
    act(H, '201 + redirect_url', 43, 'writeJSON(w, 201, created{order.ID, link.URL})', s=[18]),
    end(H, '201 Created', 'ok', 44, 'return', s=[19]),
]}

# The logic starts where the scenario starts, with the steps no code of the API does: the client and the page.
LOGIC_EDYCJA = {'lanes': [{'id': 'klient', 'el': 'klient'}, {'id': 'zamowienia', 'el': W('zamowienia')},
                          {'id': 'klient-api', 'el': W('klient-api')},
                          ORDERS_LANES[0], ORDERS_LANES[1], ORDERS_LANES[2], ORDERS_LANES[3]], 'nodes': [
    act('klient', 'Zmień adres', s=[1]),
    act('zamowienia', 'updateOrder(id, adres, version)', s=[2]),
    call('klient-api', 'PATCH /orders/{id}', 'OrderHandler.Update', s=[3]),
    act(H, 'Wersja z If-Match', 66, 'version, err := ifMatch(r)', s=[3]),
    when(H, 'jest If-Match?', br('tak'), br('nie', end(H, '428 Precondition Required', 'err', 68, 'writeError(w, ErrNoVersion); return')),
         line=67, code='if err != nil {'),
    call(H, 'Zmień zamówienie', 'OrderService.Update', 72, 'order, err := h.svc.Update(r.Context(), id, change, version)', s=[4]),
    call(S, 'Wczytaj zamówienie', 'Repository.LoadOrder', 89, 'o, err := s.repo.LoadOrder(ctx, id)'),
    act(RP, 'SELECT … FROM orders', 45, 'err := r.db.QueryRow(ctx, selectOrder, id).Scan(&o)'),
    when(S, 'o.CanChange()? (status = new)', br('tak'), br('nie',
         act(S, 'return ErrLocked', 93, 'return Order{}, ErrLocked', s=[11]),
         act(H, 'writeError → 409', 74, 'writeError(w, err) // ErrLocked → 409', s=[12]),
         end(H, '409 order_locked', 'err', 75, 'return', s=[13]), v='Zamówienie opłacone'),
         line=92, code='if !o.CanChange() {', s=[5]),
    act(S, 'Zastosuj zmianę', 95, 'before := o.Total(); o.Apply(change)'),
    when(S, 'kwota wzrosła?', br('nie'), br('tak',
         call(S, 'Dopłata', 'PaymentService.Start', 97, 'link, err = s.pay.Start(ctx, o.Extra(d))'),
         act(P, 'Płatność na różnicę', 34, 'p, err := s.gw.CreatePayment(ctx, o.Extra, returnURL(o))',
             file='api/payments/service.go')),
         line=96, code='if d := o.Total() - before; d > 0 {'),
    call(S, 'Zapisz z wersją', 'Repository.UpdateOrder', 100, 'ok, err := s.repo.UpdateOrder(ctx, o, version)', s=[6]),
    act(RP, 'UPDATE … WHERE version = $3', 68, 'tag, err := r.db.Exec(ctx, updateOrder, o.ID, o.Address, version)', s=[7, 8]),
    when(RP, 'zmieniony 1 wiersz?', br('tak'), br('nie: inna wersja',
         act(RP, 'return false', 72, 'return false, nil', s=[14]),
         act(H, 'writeError → 412', 74, 'writeError(w, ErrVersion) // → 412', s=[15]),
         end(H, '412 Precondition Failed', 'err', 75, 'return', s=[16]), v='Równoległa zmiana'),
         line=71, code='if tag.RowsAffected() == 0 {'),
    act(H, 'ETag: nowa wersja', 77, 'w.Header().Set("ETag", strconv.Quote(itoa(order.Version)))', s=[9]),
    end(H, '200 OK', 'ok', 78, 'writeJSON(w, 200, order)', s=[10]),
]}

W_, V_, K_ = 'w', 'v', 'k'
LOGIC_PLATNOSC = {'lanes': [
    {'id': 'klient', 'el': 'klient'}, {'id': 'platnosci', 'el': 'platnosci'},
    {'id': W_, 'el': 'api/webhook-ctl#WebhookHandler'}, {'id': V_, 'el': 'api/webhook-ctl#verifySignature'},
    {'id': P, 'el': 'api/plat-svc#PaymentService'}, {'id': RP, 'el': 'api/repo#Repository'},
    {'id': K_, 'el': 'worker/konsument'},
], 'nodes': [
    act('klient', 'Płaci BLIK-iem', s=[1]),
    call('platnosci', 'POST /payments/webhook', 'WebhookHandler.ServeHTTP', s=[2]),
    act(W_, 'Odczytaj ciało', 23, 'body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))', s=[2]),
    call(W_, 'Sprawdź podpis', 'verifySignature', 24, 'err = verifySignature(body, r.Header.Get("X-Signature"))', s=[3]),
    act(V_, 'HMAC-SHA256(t + body)', 60, 'mac := hmac.New(sha256.New, secret); mac.Write(signed(t, body))'),
    when(V_, 'podpis zgodny i t w oknie 5 min?', br('tak'), br('nie',
         end(W_, '400 Bad Request', 'err', 26, 'http.Error(w, "bad signature", 400); return', s=[15]), v='Zły podpis'),
         line=63, code='if !hmac.Equal(mac.Sum(nil), sig) || time.Since(t) > 5*time.Minute {'),
    act(W_, 'Zdarzenie z JSON', 28, 'var ev Event; err = json.Unmarshal(body, &ev)'),
    call(W_, 'Obsłuż zdarzenie', 'PaymentService.Handle', 31, 'err = h.pay.Handle(r.Context(), ev)', s=[4]),
    when(P, 'status = succeeded?', br('tak'), br('nie', end(P, 'inne statusy: pomiń', 'ok', 74, 'return nil')),
         line=73, code='if ev.Status != "succeeded" {'),
    region('tx', P, 'transakcja: withTx',
           call(P, 'Oznacz jako opłacone', 'Repository.MarkPaid', 77, 'changed, err := s.repo.MarkPaid(ctx, ev.ID)', s=[5]),
           act(RP, "UPDATE payments … AND status = 'pending'", 100, 'tag, err := tx.Exec(ctx, markPaid, providerID)', s=[6]),
           when(RP, 'zmieniony 1 wiersz?', br('tak'), br('nie: już opłacone',
                act(RP, 'return false', 104, 'return false, nil', s=[16]),
                end(W_, '200 OK bez zmian', 'ok', 33, 'w.WriteHeader(200) // idempotentnie', s=[17]), v='Powtórzony webhook'),
                line=103, code='if tag.RowsAffected() == 0 {'),
           act(RP, "UPDATE orders SET status = 'paid'", 107, '_, err = tx.Exec(ctx, orderPaid, orderID)', s=[7]),
           act(RP, 'INSERT outbox OrderPaid', 110, '_, err = tx.Exec(ctx, insertOutbox, "order-events", paid(orderID))', s=[8]),
           line=76, code='return withTx(ctx, func(tx Tx) error {', file='api/payments/service.go'),
    region('fork', P, 'po zatwierdzeniu',
           br('', end(W_, '200 OK', 'ok', 33, 'w.WriteHeader(200)', s=[9])),
           br('w tle: outbox → kolejka',
              act(K_, 'OrderPaid z kolejki', 41, 'case "OrderPaid": c.onPaid(ctx, msg)', s=[10, 11], file='worker/consumer.go'),
              act(K_, 'Wyślij potwierdzenie', 58, 'err := c.mail.SendReceipt(ctx, ev.Order)', s=[12], file='worker/consumer.go'),
              end(K_, 'e-mail wysłany', 'ok', s=[13, 14])),
           join=False),
]}


def scenario(id, n, d, steps, frames=(), after=None, logic=None):
    # after: for each error branch (err), the number of the main step the branch leaves the main path after; the
    # first step of the branch carries it.
    for name, number in (after or {}).items():
        next(s for s in steps if s.get('err') == name)['after'] = number
    # m stays empty: the messages between functions of the System's own scenario pages; the steps carry this one.
    sc = {'id': id, 'n': n, 'g': GROUPS[id], 'd': d, 'v': 'plan', 'm': [], 'steps': steps, 'frames': list(frames)}
    logic = generated['scenarios'].get(id, logic)
    if logic:
        sc['logic'] = logic
    scenarios.append(sc)


scenario('rejestracja', 'Rejestracja', 'Klient zakłada konto; adres zajęty kończy się błędem 409.', [
    step(K, W('rejestracja'), 'Wypełnia formularz', d='Klient podaje e-mail, hasło i zgody.'),
    step(W('rejestracja'), W('rejestracja'), 'Walidacja pól', 'self', 'Format adresu, długość hasła, zgody.'),
    step(W('rejestracja'), W('klient-api'), 'register(dane)', d='Strona woła wspólnego klienta HTTP.'),
    step(W('klient-api'), A('auth-ctl'), 'POST /auth/register', d='Żądanie utworzenia konta.',
         http='POST /auth/register\n{"email": "ola@example.com", "password": "…"}'),
    step(A('auth-ctl'), A('auth-svc'), 'register()', d='Kontroler przekazuje dane do usługi kont.'),
    step(A('auth-svc'), A('repo'), 'findUserByEmail()', d='Czy adres jest wolny?'),
    step(A('repo'), D('users'), 'SELECT users', d='Szukamy konta po adresie (także usuniętego).',
         sql="SELECT id FROM users WHERE lower(email) = lower($1)"),
    ret(D('users'), A('repo'), '0 wierszy', 'Adres wolny.'),
    ret(A('repo'), A('auth-svc'), 'brak konta'),
    step(A('auth-svc'), A('auth-svc'), 'Hash hasła (argon2)', 'self', 'Hasło nigdy nie trafia do bazy jawnie.'),
    step(A('auth-svc'), A('repo'), 'insertUser()'),
    step(A('repo'), D('users'), 'INSERT users', sql='INSERT INTO users(email, password_hash) VALUES ($1, $2) RETURNING id'),
    ret(A('repo'), A('auth-svc'), 'id konta'),
    step(A('auth-svc'), A('zdarzenia'), 'AccountCreated', 'async', 'Zdarzenie do outboxa: e-mail powitalny.'),
    ret(A('auth-ctl'), W('klient-api'), '201 Created', 'Konto utworzone.', http='201 Created\n{"id": "u_812"}'),
    ret(W('klient-api'), W('rejestracja'), 'konto'),
    ret(W('rejestracja'), K, 'Ekran „Sprawdź skrzynkę”'),
    ret(D('users'), A('repo'), '1 wiersz', 'Adres już jest w bazie.', err='Adres zajęty'),
    ret(A('auth-svc'), A('auth-ctl'), 'EmailTaken', err='Adres zajęty'),
    ret(A('auth-ctl'), W('klient-api'), '409 Conflict', http='409 Conflict\n{"error": "email_taken"}', err='Adres zajęty'),
    ret(W('rejestracja'), K, 'Komunikat „Adres jest zajęty”', err='Adres zajęty'),
], frames=[{'t': 'alt', 'c': 'adres wolny', 'a': 8, 'b': 17}, {'t': 'alt', 'c': 'adres zajęty', 'a': 18, 'b': 21},
           {'t': 'bg', 'c': 'e-mail powitalny', 'a': 14, 'b': 14}], after={'Adres zajęty': 7})

scenario('logowanie', 'Logowanie', 'Klient loguje się; zbyt wiele prób blokuje konto na 15 minut.', [
    step(K, W('logowanie'), 'Podaje e-mail i hasło'),
    step(W('logowanie'), W('klient-api'), 'login(dane)'),
    step(W('klient-api'), A('auth-ctl'), 'POST /auth/login', http='POST /auth/login\n{"email": "ola@example.com", "password": "…"}'),
    step(A('auth-ctl'), A('auth-svc'), 'login()'),
    step(A('auth-svc'), 'cache', 'INCR prób', d='Limit 5 prób na 15 minut dla adresu.'),
    ret('cache', A('auth-svc'), 'liczba prób'),
    step(A('auth-svc'), A('repo'), 'findUserByEmail()'),
    step(A('repo'), D('users'), 'SELECT users', sql='SELECT id, password_hash FROM users WHERE email = $1 AND deleted_at IS NULL'),
    ret(A('repo'), A('auth-svc'), 'konto'),
    step(A('auth-svc'), A('auth-svc'), 'Sprawdź hash', 'self'),
    step(A('auth-svc'), 'cache', 'SET sesja', d='Sesja na 30 dni, klucz to losowy token.'),
    ret(A('auth-ctl'), W('klient-api'), '200 + cookie', http='200 OK\nSet-Cookie: sid=…; HttpOnly; Secure'),
    ret(W('logowanie'), K, 'Strona konta'),
    ret(A('auth-svc'), A('auth-ctl'), 'Złe hasło', err='Złe hasło'),
    ret(A('auth-ctl'), W('klient-api'), '401 Unauthorized', http='401 Unauthorized', err='Złe hasło'),
    ret(W('logowanie'), K, '„Nieprawidłowy e-mail lub hasło”', err='Złe hasło'),
    ret(A('auth-svc'), A('auth-ctl'), 'Za dużo prób', err='Blokada'),
    ret(A('auth-ctl'), W('klient-api'), '429 Too Many Requests', http='429 Too Many Requests\nRetry-After: 900', err='Blokada'),
    ret(W('logowanie'), K, '„Spróbuj za 15 minut”', err='Blokada'),
], frames=[{'t': 'alt', 'c': 'mniej niż 5 prób', 'a': 7, 'b': 13}, {'t': 'alt', 'c': 'złe hasło', 'a': 14, 'b': 16},
           {'t': 'alt', 'c': '5 prób i więcej', 'a': 17, 'b': 19}], after={'Złe hasło': 10, 'Blokada': 6})

scenario('usuniecie-konta', 'Usunięcie konta', 'Klient usuwa konto; otwarte zamówienia blokują usunięcie.', [
    step(K, W('konto'), 'Usuń konto'),
    step(W('konto'), W('konto'), 'Potwierdzenie hasłem', 'self'),
    step(W('konto'), W('klient-api'), 'deleteAccount()'),
    step(W('klient-api'), A('konto-ctl'), 'DELETE /account', http='DELETE /account\nCookie: sid=…'),
    step(A('konto-ctl'), A('auth-svc'), 'deleteAccount()'),
    step(A('auth-svc'), A('repo'), 'openOrders()'),
    step(A('repo'), D('orders'), 'SELECT orders', sql="SELECT count(*) FROM orders WHERE user_id = $1 AND status IN ('new','paid')"),
    ret(A('repo'), A('auth-svc'), '0 otwartych'),
    step(A('auth-svc'), A('repo'), 'anonymize()'),
    step(A('repo'), D('users'), 'UPDATE users', d='Dane osobowe znikają, zamówienia zostają do księgowości.',
         sql="UPDATE users SET email = 'deleted-' || id, password_hash = '', deleted_at = now() WHERE id = $1"),
    step(A('auth-svc'), 'cache', 'DEL sesje', d='Wylogowanie ze wszystkich urządzeń.'),
    step(A('auth-svc'), A('zdarzenia'), 'AccountDeleted', 'async'),
    step(A('zdarzenia'), D('outbox'), 'INSERT outbox', sql="INSERT INTO outbox(topic, payload) VALUES ('order-events', $1)"),
    ret(A('konto-ctl'), W('klient-api'), '204 No Content', http='204 No Content'),
    ret(W('konto'), K, 'Ekran pożegnania'),
    step(D('outbox'), Q, 'AccountDeleted', 'async', 'Relay outboxa publikuje zdarzenie.'),
    step(Q, R('konsument'), 'AccountDeleted', 'async'),
    step(R('konsument'), R('mailer'), 'sendGoodbye()'),
    step(R('mailer'), 'email', 'POST /messages', 'async', http='POST https://mail.example/v3/messages'),
    ret(A('auth-svc'), A('konto-ctl'), 'Otwarte zamówienia', err='Otwarte zamówienia'),
    ret(A('konto-ctl'), W('klient-api'), '409 Conflict', http='409 Conflict\n{"error": "open_orders"}', err='Otwarte zamówienia'),
    ret(W('konto'), K, '„Najpierw zakończ zamówienia”', err='Otwarte zamówienia'),
], frames=[{'t': 'alt', 'c': 'brak otwartych zamówień', 'a': 9, 'b': 15},
           {'t': 'bg', 'c': 'e-mail pożegnalny', 'a': 16, 'b': 19},
           {'t': 'alt', 'c': 'są otwarte zamówienia', 'a': 20, 'b': 22}], after={'Otwarte zamówienia': 7})

scenario('koszyk', 'Dodanie do koszyka', 'Klient dodaje produkt; brak towaru odrzuca pozycję.', [
    step(K, W('koszyk'), 'Dodaj do koszyka'),
    step(W('koszyk'), W('klient-api'), 'addItem(produkt, 1)'),
    step(W('klient-api'), A('koszyk-ctl'), 'POST /cart/items', http='POST /cart/items\n{"product_id": "p_17", "qty": 1}'),
    step(A('koszyk-ctl'), A('koszyk-svc'), 'add()'),
    step(A('koszyk-svc'), A('repo'), 'stock(produkt)'),
    step(A('repo'), D('order_items'), 'SELECT zarezerwowane', sql="SELECT sum(qty) FROM order_items oi JOIN orders o ON o.id = oi.order_id WHERE product_id = $1 AND o.status = 'new'"),
    ret(A('repo'), A('koszyk-svc'), 'dostępne: 4'),
    step(A('koszyk-svc'), A('repo'), 'saveCart()'),
    step(A('repo'), D('carts'), 'UPSERT carts', sql='INSERT INTO carts(user_id, items) VALUES ($1, $2) ON CONFLICT (user_id) DO UPDATE SET items = $2, updated_at = now()'),
    ret(A('koszyk-ctl'), W('klient-api'), '200 + koszyk', http='200 OK\n{"items": [...], "total": 129.00}'),
    ret(W('koszyk'), K, 'Licznik koszyka +1'),
    ret(A('koszyk-svc'), A('koszyk-ctl'), 'OutOfStock', err='Brak towaru'),
    ret(A('koszyk-ctl'), W('klient-api'), '422', http='422 Unprocessable Entity\n{"error": "out_of_stock"}', err='Brak towaru'),
    ret(W('koszyk'), K, '„Produkt niedostępny”', err='Brak towaru'),
], frames=[{'t': 'alt', 'c': 'towar jest', 'a': 8, 'b': 11}, {'t': 'alt', 'c': 'brak towaru', 'a': 12, 'b': 14}], after={'Brak towaru': 7})

scenario('zamowienie', 'Utworzenie zamówienia', 'Klient składa zamówienie z koszyka i przechodzi do płatności.', [
    step(K, W('kasa'), 'Zamawiam i płacę', bf='CheckoutPage.submit'),
    step(W('kasa'), W('kasa'), 'Adres i dostawa', 'self', af='CheckoutPage.submit'),
    step(W('kasa'), W('klient-api'), 'createOrder()', af='CheckoutPage.submit', bf='createOrder'),
    step(W('klient-api'), A('zam-ctl'), 'POST /orders', af='createOrder', bf='OrderHandler.Create', http='POST /orders\nIdempotency-Key: 7f3c…\n{"address": {...}, "delivery": "kurier"}'),
    step(A('zam-ctl'), A('zam-svc'), 'create()', af='OrderHandler.Create', bf='OrderService.Create'),
    step(A('zam-svc'), A('repo'), 'loadCart()', af='OrderService.Create', bf='Repository.LoadCart'),
    step(A('repo'), D('carts'), 'SELECT carts', sql='SELECT items FROM carts WHERE user_id = $1'),
    ret(A('repo'), A('zam-svc'), 'pozycje', af='Repository.LoadCart', bf='OrderService.Create'),
    step(A('zam-svc'), A('repo'), 'insertOrder() w transakcji', af='OrderService.Create', bf='Repository.InsertOrder'),
    step(A('repo'), D('orders'), 'INSERT orders', af='Repository.InsertOrder', sql="INSERT INTO orders(user_id, status, total, address) VALUES ($1, 'new', $2, $3) RETURNING id"),
    step(A('repo'), D('order_items'), 'INSERT order_items', af='Repository.InsertOrder', sql='INSERT INTO order_items(order_id, product_id, qty, price) SELECT …'),
    step(A('repo'), D('carts'), 'DELETE carts', sql='DELETE FROM carts WHERE user_id = $1'),
    step(A('zam-svc'), A('plat-svc'), 'startPayment()', af='OrderService.Create', bf='PaymentService.Start'),
    step(A('plat-svc'), 'platnosci', 'POST /v1/payments', af='PayClient.CreatePayment', http='POST https://pay.example/v1/payments\n{"amount": 12900, "currency": "PLN", "return_url": "…"}'),
    ret('platnosci', A('plat-svc'), 'redirect_url', bf='PayClient.CreatePayment'),
    step(A('plat-svc'), A('repo'), 'insertPayment()', af='PaymentService.Start', bf='Repository.InsertPayment'),
    step(A('repo'), D('payments'), 'INSERT payments', af='Repository.InsertPayment', sql="INSERT INTO payments(order_id, provider_id, status, amount) VALUES ($1, $2, 'pending', $3)"),
    ret(A('zam-ctl'), W('klient-api'), '201 + redirect_url', af='OrderHandler.Create', http='201 Created\n{"order_id": "o_5521", "redirect_url": "https://pay.example/…"}'),
    ret(W('kasa'), K, 'Przekierowanie do bramki'),
    ret(A('repo'), A('zam-svc'), 'Pusty koszyk', err='Pusty koszyk'),
    ret(A('zam-ctl'), W('klient-api'), '422', http='422 Unprocessable Entity\n{"error": "empty_cart"}', err='Pusty koszyk'),
    ret(W('kasa'), K, '„Koszyk jest pusty”', err='Pusty koszyk'),
    ret('platnosci', A('plat-svc'), 'timeout 10 s', err='Bramka nie odpowiada'),
    step(A('plat-svc'), A('repo'), 'status = payment_failed', err='Bramka nie odpowiada'),
    ret(A('zam-ctl'), W('klient-api'), '502', http='502 Bad Gateway\n{"error": "payment_unavailable"}', err='Bramka nie odpowiada'),
    ret(W('kasa'), K, '„Spróbuj zapłacić za chwilę”', err='Bramka nie odpowiada'),
    ret(A('zam-svc'), A('zam-ctl'), 'ErrOutOfStock', af='OrderService.Create', bf='OrderHandler.Create', err='Brak towaru'),
    ret(A('zam-ctl'), W('klient-api'), '409', af='OrderHandler.Create', http='409 Conflict\n{"error": "out_of_stock", "product_id": 812}', err='Brak towaru'),
    ret(W('kasa'), K, '„Produktu zabrakło, popraw koszyk”', err='Brak towaru'),
], frames=[{'t': 'opt', 'c': 'koszyk niepusty', 'a': 9, 'b': 19}, {'t': 'alt', 'c': 'koszyk pusty', 'a': 20, 'b': 22},
           {'t': 'alt', 'c': 'bramka milczy 10 s', 'a': 23, 'b': 26}, {'t': 'alt', 'c': 'brak towaru', 'a': 27, 'b': 29}],
   after={'Pusty koszyk': 7, 'Bramka nie odpowiada': 14, 'Brak towaru': 8}, logic=LOGIC_ZAMOWIENIE)

scenario('platnosc', 'Opłacenie przez webhook', 'Bramka potwierdza płatność; zamówienie staje się opłacone, klient dostaje e-mail.', [
    step(K, 'platnosci', 'Płaci BLIK-iem'),
    step('platnosci', A('webhook-ctl'), 'POST /payments/webhook', 'async', bf='WebhookHandler.ServeHTTP', d= 'Bramka woła nas, gdy płatność się zakończy.',
         http='POST /payments/webhook\nX-Signature: t=…,v1=…\n{"id": "pay_88", "status": "succeeded"}'),
    step(A('webhook-ctl'), A('webhook-ctl'), 'Sprawdź podpis HMAC', 'self', af='WebhookHandler.ServeHTTP', bf='verifySignature'),
    step(A('webhook-ctl'), A('plat-svc'), 'handle(event)', af='WebhookHandler.ServeHTTP', bf='PaymentService.Handle'),
    step(A('plat-svc'), A('repo'), 'markPaid() w transakcji', af='PaymentService.Handle', bf='Repository.MarkPaid'),
    step(A('repo'), D('payments'), 'UPDATE payments', af='Repository.MarkPaid', d='provider_id jest unikalny, więc powtórzony webhook nic nie zmienia.',
         sql="UPDATE payments SET status = 'succeeded' WHERE provider_id = $1 AND status = 'pending'"),
    step(A('repo'), D('orders'), 'UPDATE orders', af='Repository.MarkPaid', sql="UPDATE orders SET status = 'paid', version = version + 1 WHERE id = $1"),
    step(A('repo'), D('outbox'), 'INSERT OrderPaid', af='Repository.MarkPaid', sql="INSERT INTO outbox(topic, payload) VALUES ('order-events', '{\"type\":\"OrderPaid\"}')"),
    ret(A('webhook-ctl'), 'platnosci', '200 OK', http='200 OK'),
    step(D('outbox'), Q, 'OrderPaid', 'async'),
    step(Q, R('konsument'), 'OrderPaid', 'async'),
    step(R('konsument'), R('mailer'), 'sendReceipt()'),
    step(R('mailer'), 'email', 'POST /messages', 'async', http='POST https://mail.example/v3/messages\n{"template": "receipt"}'),
    ret('email', K, 'E-mail z potwierdzeniem', 'async'),
    ret(A('webhook-ctl'), 'platnosci', '400 zły podpis', http='400 Bad Request', err='Zły podpis'),
    ret(A('repo'), A('plat-svc'), '0 wierszy: już opłacone', err='Powtórzony webhook'),
    ret(A('webhook-ctl'), 'platnosci', '200 OK (bez zmian)', http='200 OK', err='Powtórzony webhook'),
], frames=[{'t': 'opt', 'c': 'podpis poprawny', 'a': 4, 'b': 9}, {'t': 'bg', 'c': 'potwierdzenie e-mailem', 'a': 10, 'b': 14},
           {'t': 'alt', 'c': 'zły podpis', 'a': 15, 'b': 15}, {'t': 'alt', 'c': 'webhook drugi raz', 'a': 16, 'b': 17}], after={'Zły podpis': 3, 'Powtórzony webhook': 6}, logic=LOGIC_PLATNOSC)

scenario('edycja', 'Edycja zamówienia', 'Klient zmienia adres nieopłaconego zamówienia; równoległa zmiana daje konflikt.', [
    step(K, W('zamowienia'), 'Zmień adres'),
    step(W('zamowienia'), W('klient-api'), 'updateOrder(id, adres, version)'),
    step(W('klient-api'), A('zam-ctl'), 'PATCH /orders/{id}', bf='OrderHandler.Update', http='PATCH /orders/o_5521\nIf-Match: "3"\n{"address": {...}}'),
    step(A('zam-ctl'), A('zam-svc'), 'update()', af='OrderHandler.Update', bf='OrderService.Update'),
    step(A('zam-svc'), A('zam-svc'), 'Czy status = new?', 'self', af='OrderService.Update', bf='Order.CanChange'),
    step(A('zam-svc'), A('repo'), 'updateOrder()', af='OrderService.Update', bf='Repository.UpdateOrder'),
    step(A('repo'), D('orders'), 'UPDATE orders', af='Repository.UpdateOrder', sql='UPDATE orders SET address = $2, version = version + 1 WHERE id = $1 AND version = $3'),
    ret(A('repo'), A('zam-svc'), '1 wiersz'),
    ret(A('zam-ctl'), W('klient-api'), '200 OK', http='200 OK\nETag: "4"'),
    ret(W('zamowienia'), K, 'Nowy adres'),
    ret(A('zam-svc'), A('zam-ctl'), 'Już opłacone', err='Zamówienie opłacone'),
    ret(A('zam-ctl'), W('klient-api'), '409', http='409 Conflict\n{"error": "order_locked"}', err='Zamówienie opłacone'),
    ret(W('zamowienia'), K, '„Napisz do obsługi”', err='Zamówienie opłacone'),
    ret(A('repo'), A('zam-svc'), '0 wierszy: inna wersja', err='Równoległa zmiana'),
    ret(A('zam-ctl'), W('klient-api'), '412', http='412 Precondition Failed', err='Równoległa zmiana'),
    ret(W('zamowienia'), K, '„Odśwież i spróbuj ponownie”', err='Równoległa zmiana'),
], frames=[{'t': 'alt', 'c': 'status new', 'a': 6, 'b': 10}, {'t': 'alt', 'c': 'opłacone', 'a': 11, 'b': 13},
           {'t': 'alt', 'c': 'wersja nieaktualna', 'a': 14, 'b': 16}], after={'Zamówienie opłacone': 5, 'Równoległa zmiana': 7}, logic=LOGIC_EDYCJA)

scenario('anulowanie', 'Anulowanie zamówienia', 'Klient anuluje zamówienie; opłacone wraca przez zwrot w tle.', [
    step(K, W('zamowienia'), 'Anuluj'),
    step(W('zamowienia'), W('klient-api'), 'cancelOrder(id)'),
    step(W('klient-api'), A('zam-ctl'), 'POST /orders/{id}/cancel', http='POST /orders/o_5521/cancel'),
    step(A('zam-ctl'), A('zam-svc'), 'cancel()'),
    step(A('zam-svc'), A('repo'), 'cancelOrder()'),
    step(A('repo'), D('orders'), 'UPDATE orders', sql="UPDATE orders SET status = 'cancelled' WHERE id = $1 AND status IN ('new','paid') RETURNING status"),
    step(A('repo'), D('outbox'), 'INSERT OrderCancelled', sql="INSERT INTO outbox(topic, payload) VALUES ('order-events', …)"),
    ret(A('zam-ctl'), W('klient-api'), '202 Accepted', http='202 Accepted'),
    ret(W('zamowienia'), K, 'Status „Anulowane”'),
    step(D('outbox'), Q, 'OrderCancelled', 'async'),
    step(Q, R('konsument'), 'OrderCancelled', 'async'),
    step(R('konsument'), A('plat-svc'), 'POST /internal/refunds', d='Tylko gdy zamówienie było opłacone.', http='POST /internal/refunds\n{"order_id": "o_5521"}'),
    step(A('plat-svc'), 'platnosci', 'POST /v1/refunds', http='POST https://pay.example/v1/refunds'),
    step(A('plat-svc'), D('payments'), 'UPDATE payments', sql="UPDATE payments SET status = 'refunded' WHERE order_id = $1"),
    step(R('konsument'), R('mailer'), 'sendCancelled()'),
    step(R('mailer'), 'email', 'POST /messages', 'async'),
    ret(A('zam-svc'), A('zam-ctl'), 'Już wysłane', err='Paczka wysłana'),
    ret(A('zam-ctl'), W('klient-api'), '409', http='409 Conflict\n{"error": "already_shipped"}', err='Paczka wysłana'),
    ret(W('zamowienia'), K, '„Zamówienie jest w drodze — zwróć je”', err='Paczka wysłana'),
], frames=[{'t': 'bg', 'c': 'zwrot i e-mail', 'a': 10, 'b': 16}, {'t': 'opt', 'c': 'zamówienie opłacone', 'a': 12, 'b': 14},
           {'t': 'alt', 'c': 'paczka już wysłana', 'a': 17, 'b': 19}], after={'Paczka wysłana': 6})

scenario('wysylka', 'Wysyłka przez obsługę', 'Obsługa nadaje paczkę; kurier zwraca numer przesyłki, klient dostaje e-mail.', [
    step(O, 'panel/lista', 'Wybiera opłacone zamówienie'),
    step('panel/lista', A('zam-ctl'), 'GET /orders?status=paid', http='GET /orders?status=paid'),
    step(A('zam-ctl'), A('repo'), 'listOrders()'),
    step(A('repo'), D('orders'), 'SELECT orders', sql="SELECT * FROM orders WHERE status = 'paid' ORDER BY created_at"),
    ret(A('zam-ctl'), 'panel/lista', '200 + lista'),
    step(O, 'panel/wysylka', 'Wpisuje wagę i wymiary'),
    step('panel/wysylka', A('zam-ctl'), 'POST /orders/{id}/shipment', http='POST /orders/o_5521/shipment\n{"weight_kg": 1.2, "size": "A"}'),
    step(A('zam-ctl'), A('zam-svc'), 'ship()'),
    step(A('zam-svc'), A('repo'), 'markShipping()'),
    step(A('repo'), D('orders'), 'UPDATE orders', sql="UPDATE orders SET status = 'shipping' WHERE id = $1 AND status = 'paid'"),
    step(A('repo'), D('outbox'), 'INSERT OrderShipped'),
    ret(A('zam-ctl'), 'panel/wysylka', '202 Accepted'),
    step(D('outbox'), Q, 'OrderShipped', 'async'),
    step(Q, R('konsument'), 'OrderShipped', 'async'),
    step(R('konsument'), R('kurier-svc'), 'orderPickup()'),
    step(R('kurier-svc'), 'kurier', 'POST /shipments', http='POST https://courier.example/api/shipments'),
    ret('kurier', R('kurier-svc'), 'numer przesyłki'),
    step(R('kurier-svc'), A('zam-ctl'), 'PATCH /internal/orders/{id}', http='PATCH /internal/orders/o_5521\n{"tracking": "PL123…"}'),
    step(R('konsument'), R('mailer'), 'sendShipped()'),
    step(R('mailer'), 'email', 'POST /messages', 'async'),
    ret('email', K, 'E-mail z numerem przesyłki', 'async'),
    ret('kurier', R('kurier-svc'), '503', err='Kurier niedostępny'),
    step(R('kurier-svc'), Q, 'ponów za 5 min', 'async', 'Wiadomość wraca do kolejki z opóźnieniem; po 5 próbach trafia do obsługi.',
         err='Kurier niedostępny'),
], frames=[{'t': 'bg', 'c': 'zamówienie kuriera', 'a': 13, 'b': 21}, {'t': 'alt', 'c': 'kurier odpowiada 503', 'a': 22, 'b': 23}], after={'Kurier niedostępny': 16})

units = {
    'format': 'units/1',
    'about': 'Sklep testowy: przykład mapy scenariuszy (C4 od ogółu do szczegółu i sekwencje).',
    'project': {'n': 'Sklep testowy', 'd': 'Sklep internetowy: konta, koszyk, zamówienia, płatności i wysyłka.'},
    'systems': [{'id': 'sklep', 'n': 'Sklep internetowy', 'd': 'Wszystko, co zbudowaliśmy sami: aplikacje, API, baza, '
                 'kolejka i procesy w tle.'}],
    'participants': [],
    'services': services,
    'functions': [],
    'sync': [],
    'exchanges': [],
    'scenarios': scenarios,
}

if __name__ == '__main__':
    with open(OUT, 'w', encoding='utf-8') as out:
        json.dump(units, out, ensure_ascii=False, indent=1)
        out.write('\n')
    parts = sum(len(s.get('parts', [])) for s in services)
    print(len(services), 'services,', parts, 'parts,', len(scenarios), 'scenarios,',
          sum(len(s['steps']) for s in scenarios), 'steps')
