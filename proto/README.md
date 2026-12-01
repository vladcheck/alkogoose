# gRPC services — ports

| Service        | Package              | Port |
| -------------- | -------------------- | ---- |
| AuthService    | alkogoose.auth.v1    | 9001 |
| ProfileService | alkogoose.profile.v1 | 9002 |
| MediaService   | alkogoose.media.v1   | 9003 |
| ProductService | alkogoose.product.v1 | 9004 |
| CatalogService | alkogoose.catalog.v1 | 9005 |
| CartService    | alkogoose.cart.v1    | 9006 |
| VibeService    | alkogoose.vibe.v1    | 9007 |
| OrderService   | alkogoose.order.v1   | 9008 |
| PaymentService | alkogoose.payment.v1 | 9009 |

Ports belong to deployment config; protos carry no port info. The REST BFF gateway listens on 8080.
