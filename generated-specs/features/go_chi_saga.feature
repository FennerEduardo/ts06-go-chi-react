# language: es
@aggregate:Order @owner:customer_id
Característica: Pedidos con saga idempotente
  Como cliente de la tienda
  Quiero confirmar mi pedido una sola vez, aunque repita la solicitud
  Para no pagar dos veces ni quedarme con un pedido a medias

  @command:ConfirmOrder @event:OrderConfirmed
  Escenario: Confirmar un pedido
    Cuando el cliente confirma un pedido
      | product_code | quantity | amount | currency |
      | cafe-500     | 2        | 120.00 | USD      |
    Entonces el pedido queda registrado
    Y se puede consultar con los datos enviados
    Y se publica un evento OrderConfirmed

  @command:ConfirmOrder
  Escenario: Repetir la solicitud con la misma clave de idempotencia
    Dado un pedido registrado con la clave de idempotencia "IDEM-GO-122"
    Cuando el cliente envía la misma solicitud dos veces con la misma clave de idempotencia
    Entonces existe un solo pedido

  @command:ConfirmOrder
  Escenario: Rechazar la misma clave con otros datos
    Dado un pedido registrado con la clave de idempotencia "IDEM-GO-122"
    Cuando el cliente repite la solicitud con la misma clave de idempotencia y otros datos
    Entonces se rechaza porque la clave de idempotencia ya fue usada

  @command:ConfirmOrder
  Escenario: Rechazar un pedido con un importe negativo
    Cuando el cliente confirma un pedido con estos datos
      | product_code | quantity | amount | currency |
      | cafe-500     | 1        | -5.00  | USD      |
    Entonces el pedido es rechazado porque el importe es inválido

  @command:CancelOrder @event:OrderCancelled
  Escenario: Cancelar el pedido cuando el pago no responde en 5 segundos
    Dado un pedido registrado sin respuesta del pago
    Cuando el sistema cancela el pedido
      | reason                 |
      | el pago no respondió   |
    Entonces la cancelación queda registrada
    Y se publica un evento OrderCancelled

  Escenario: Ocultar el pedido a otro cliente
    Dado un pedido registrado por un cliente autenticado
    Cuando otro cliente consulta el pedido
    Entonces el pedido no se encuentra
