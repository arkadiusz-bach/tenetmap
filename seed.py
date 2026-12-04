"""The demo project: an order process with tasks for people and agents."""


def node(id, label, type, x, y, owner, description, *assumptions, parent=None, sequence=None):
    value = dict(
        id=id, label=label, type=type, x=x, y=y, owner=owner, parent=parent,
        description=description, assumptions=list(assumptions),
    )
    if sequence is not None:
        value["sequence"] = sequence
    return value


def edge(id, source, target, label="", condition=""):
    return dict(id=id, source=source, target=target, label=label, condition=condition,
                description="", assumptions=[])


def payment_sequence():
    """The order of the messages sent during the authorization."""
    return {
        "participants": ["Shop", "Operator", "Bank"],
        "messages": [
            {"from": "Shop", "to": "Operator", "label": "Request authorization"},
            {"from": "Operator", "to": "Bank", "label": "Check the payment"},
            {"from": "Bank", "to": "Operator", "label": "Pass on the decision"},
            {"from": "Operator", "to": "Shop", "label": "Return the result"},
        ],
    }


def payment_submap():
    """The steps of the subdiagram and their coordinates inside the node authorize."""
    return [
        node("authorize-request", "Authorization request", "start", 30, 30, "Codex",
             "The shop sends the operator the ID of the order and the amount.", parent="authorize"),
        node("authorize-check", "Bank check", "action", 330, 30, "Claude",
             "The operator gets the bank's decision on the transaction.", parent="authorize"),
        node("authorize-result", "Result saved", "end", 630, 30, "Codex",
             "The shop attaches the decision to the order.", parent="authorize"),
    ], [
        edge("e-authorize-check", "authorize-request", "authorize-check", "Request"),
        edge("e-authorize-result", "authorize-check", "authorize-result", "Decision"),
    ]


def demo():
    children, transitions = payment_submap()
    return dict(
        id="orders",
        name="Order system",
        revision=1,
        nodes=[
            node(
                "order",
                "New order",
                "start",
                30,
                20,
                "Anna",
                "The customer starts placing an order.",
            ),
            node(
                "cart",
                "Cart check",
                "action",
                300,
                20,
                "Codex",
                "Check that the products are available and their current price.",
                "The price includes the chosen delivery method.",
            ),
            node(
                "method",
                "Payment method",
                "action",
                570,
                20,
                "Anna",
                "The customer chooses one of the available payment methods.",
            ),
            node(
                "authorize",
                "Authorization",
                "action",
                570,
                184,
                "Claude",
                "The payment operator returns the result of the authorization.",
                sequence=payment_sequence(),
            ),
            node(
                "payment",
                "Payment result",
                "decision",
                300,
                184,
                "Codex",
                "The result of the authorization decides whether the order goes to fulfillment or the customer sees a refusal.",
                "An order goes to fulfillment only after the payment is confirmed.",
                "A declined payment keeps the contents of the cart.",
            ),
            node(
                "declined",
                "Refusal message",
                "action",
                30,
                184,
                "Claude",
                "Show the customer the reason for the refusal and the next steps.",
            ),
            node(
                "fulfill",
                "Fulfillment",
                "action",
                300,
                348,
                "Marek",
                "Pass the paid order on to fulfillment.",
            ),
            node(
                "done",
                "Order complete",
                "end",
                570,
                348,
                "Marek",
                "Finish the process and notify the customer.",
            ),
            *children,
        ],
        edges=[
            edge("e-cart", "order", "cart"),
            edge("e-method", "cart", "method"),
            edge("e-auth", "method", "authorize"),
            edge("e-payment", "authorize", "payment"),
            edge(
                "e-declined",
                "payment",
                "declined",
                "Declined",
                "The operator declined the authorization",
            ),
            edge(
                "e-accepted",
                "payment",
                "fulfill",
                "Accepted",
                "The operator approved the payment",
            ),
            edge("e-done", "fulfill", "done"),
            *transitions,
        ],
        tasks=[
            dict(
                id="t-retry",
                label="Handle a payment retry",
                status="todo",
                owner=None,
                anchors=["payment", "e-declined"],
                depends=[],
            ),
            dict(
                id="t-auth",
                label="Check the authorization result",
                status="in_progress",
                owner="Codex",
                anchors=["payment", "authorize"],
                depends=[],
            ),
            dict(
                id="t-copy",
                label="Prepare the refusal message",
                status="review",
                owner="Claude",
                anchors=["declined", "e-declined"],
                depends=[],
            ),
            dict(
                id="t-cart",
                label="Verify the availability of products",
                status="done",
                owner="Anna",
                anchors=["cart"],
                depends=[],
            ),
            dict(
                id="t-ship",
                label="Check the handover to fulfillment",
                status="blocked",
                owner="Marek",
                anchors=["fulfill"],
                depends=["t-auth"],
            ),
        ],
    )
