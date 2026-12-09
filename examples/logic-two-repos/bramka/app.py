"""The payment gateway's repository: another team, another language. Its entry is known to the shop only by the
contract key http:POST /v1/payments."""

# @logic error InvalidAmount status=422 code=invalid_amount


# @logic fn create_payment entry="http:POST /v1/payments"
def create_payment(request, db):
    payment = request.json
    # @logic if "kwota dodatnia?" then=nie else=tak v="Odmowa"
    if payment["amount"] <= 0:
        # @logic raise InvalidAmount "422 invalid_amount" s=6 up=7
        return {"error": "invalid_amount"}, 422
    # @logic act "INSERT payments" s=3
    row = db.insert("payments", amount=payment["amount"], status="pending")
    # @logic act "201 + Location" s=4
    return {"id": row.id}, 201, {"Location": "https://pay.example/p/%s" % row.id}
