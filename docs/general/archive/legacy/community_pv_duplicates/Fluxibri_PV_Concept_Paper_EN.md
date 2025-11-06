---
title: Fluxibri: Intelligent power generation
summary: Detailed concept paper on PV and AI integration (English)
updated: 2025-09-25
lang: en
---

# Fluxibri: Intelligent power generation with AI integration
# # Executive Summary
Like a hummingbird gliding above bright blossoms, Fluxibri blends photovoltaics with AI for a seamless flow of energy.

Energy self‑sufficiency meets digital sovereignty: Fluxibri combines local renewable power with artificial intelligence. The idea is to produce electricity on site and use it intelligently to reduce costs and gain independence from big utilities. Numerous studies show that AI can optimize the energy system and accelerate the growth of renewables[^1]. Policies highlight that digital sovereignty—for example through open, locally run AI—is essential for competitiveness and security; reliance on non‑European cloud providers threatens the autonomy of business and government[^2]. Fluxibri tackles both issues: local AI nodes powered by solar energy help communities and companies cut costs while keeping control.
Economic and meaningfulness: Intelligent generation of electricity is now amortized in
a few years. Photovoltaic systems have become so affordable that even small systems are theirs
Record expenditure after 2–5 years [^3]. AI-based energy management increases this
Using benefits: Through forward -looking controls, self -consumption rates can be increased and
Smooth load tips. This means that renewable systems are used more efficiently and network references are used
minimized. In addition, cloud costs and dependencies drop through local automation-a
Strategic advantage. Especially against the background that the training of large AI models enormous
Can devour the amounts (GPT - 3 consumed according to study 1287 MWh, enough for 120 households [^4]
), Fluxibri shows a sustainable path: insert AI decentralized, where green electricity flows.
This creates a synergy effect from energy transition and digitization.
Strategic use: Fluxibri pursues a joint -oriented model. Through local
Energy generation and use will be resilient -microgrids increase the supply
Security for crises. At the same time, profits and data remain on site, which regional added value
and strengthens trust. From energy self -sufficient to digital sovereignty: this vision is the red thread.
If you create your own electricity yourself, you can also operate your digital infrastructure yourself. Fluxibriknotes - as part of a cooperative - allow members to make Ki Made in community
to use. This makes it independent of volatile energy prices and big-tech platforms. In total
offers intelligent, AI-integrated electricity generation economic savings, ecological savings
Sustainability and strategic autonomy. The following four use cases illustrate these advantages
in different contexts.
# ## Variant 1: non-profit (technically experienced NGO director)
Persona & pain point
Sabine, mid-40, is the technically experienced director of a non-profit environmental NGO in Berlin. Her
Association operates a small educational center with an office and server room. Pain point: high
Electricity invoices and the desire to operate IT infrastructure in accordance with data protection. Sabine annoys
about rising energy prices and that sensitive project data is due to the lack of its own
Computing power in cloud services must be outsourced-which neither inexpensive nor with the
Association values (data protection, sustainability) is compatible. She is looking for a solution to pay electricity costs
lower and at the same time become independent of external cloud providers.
Problem
The NGO operates PCs, small server software for your educational program and lighting/heating
downtown. So far, it receives conventional network electricity; Renewable energies are ideological
Wanted, but an energy supplier ecostrom tariff was too inflexible. There is also a AI-based
Analysis tool (for environmental project data) for discussion - but its cloud company would be ongoing
Attach fees and data protection questions. In short: high fixed costs and missing
Sovereignty prevent the NGO preventing their digitization. Without its own investment, there is a risk
Compromise: either do without AI or bite and pay cloud (with an uncertain
Data security). Sabine needs a way, at the same time climate -friendly and digitally autonomous
act.
Solution through Fluxibri
Sabine opts for Fluxibri as a all-round solution. Installed on the roof of the education center
The association A 5KWP photovoltaic system with battery storage. Fluxibri controls as a local AI assistant
The energy flows and at the same time provide an EDGE-AI server. Specifically, this means: during the day
Solar power supplies the IT devices; Excess energy loads the memory. In the evening when courses run
Electricity is removed from the battery. The AI integrated in the Fluxibri node (a locally running
Language model) takes on tasks such as analyzing environmental measurement data and providing
A chatbot assistance system for the club website-everything without a cloud, right on site. The kisoftware dynamically adapts their electricity consumption: arithmetic jobs (e.g. training runs, backups)
are laid by Fluxibri for sunny hours. In this way, energy costs and cloud fees decrease
at the same time. Sabine keeps complete control over the data because nothing leaves the house. About it
In addition, the NGO participates in the Fluxibri cooperative-which fits ideally, because the project goal (“Ki
+ Renewable for everyone ”) covers with their club goals. The members of the NGO experience immediately,
How energy self-sufficient works and the IT department is happy about open source AI under its own
Direction.
Computing
A practical example illustrates the benefits: The 5KWP solar system in Berlin creates round every year
5,000kWh green electricity. Without memory and control, the association could maybe 20% of them themselves
Consume (mainly in the office during the day), feed the rest into the network. With Fluxibri it rises
Self-consumption to approx. 70%-thanks to clever load shift (e.g. running the AI server updates
at noon) and battery storage for the evening. With a current price of 30 ct/kWh, this corresponds
Around 3,500 kWh self -consumption or around € 1,050 savings each year compared to reference current. The
Remaining ~ 1.500KWh feed in the current EEG feed-in tariff (around 8 ct/kWh)
Additionally approx. € 120. Investment costs of e.g. € 12,000 (solar system including storage,
minus funding). Due to 0% sales tax on PV systems since 2023, the NGO
already save almost 19%. If you calculate funding (see below), the system amortizes
in ~ 8 years. IT side, the NGO saves an additional € 100 per month to cloud costs, since the AI tasks
Now run locally - this corresponds to another € 1,200 annually. In total, money will be made from the first year
Saved and generated after full anamortization of annual surplus - money that is in
Education program flows instead of in electricity bill or cloud subscription.
Funding opportunities
There are attractive grants, especially for non -profit organizations. Supported in Germany
The national climate protection initiative (NKI) diverse climate protection projects in clubs and municipalities
financially. For example, up to 40% of the investment costs can be via certain NKI programs
a PV system for non-profit organizations (as of 2025). Also regional
Funding is ready: The state of Berlin, for example, promotes energetic measures by clubs in
Framework of his climate protection fund. In addition, the general benefits apply: thanks
Tax exemptions must not have any earnings tax for up to 30 kW PV performance
still pay sales tax - which in particular small NGOs bureaucratic hurdles and costs
saved. Our sample NGO was able to grant a 30% grant for the
Receive memory battery and use low-interest KfW loans for the rest. Note: Each
Application for funding requires some advance; Sabine made the application before she
installed to wait for the promise (KfW and many programs request application
Completion).
Technical implementation
Sabines Ngo's implementation took place in cooperation with a local energy cooperative.
Technically, the solution is: (1) of the PV system with hybrid inverter and battery memory,
(2) a Fluxibri-node box-a mini server (comparable to a powerful mini-PC) with the
Fluxibri software stack-and (3) connected sensors/actuators. Fluxibri reaches over open interfaces
(e.g. Modbus/TCP) to the inverter and the smart meter to get real-time data:
Current PV performance, battery stand, building load. Based on this data and embedded AI models
Forecasts Fluxibri, for example, the expected solar production for the next few hours (under inclusion
Local weather data) and the expected consumption (e.g. meeting with projector and PC use). Based on these forecasts, Fluxibri then automatically controls certain consumers: im
NGO office, for example, was hung on intelligent sockets that were not security-critical consumers
Switch on the Fluxibri in the event of an electricity surplus (such as electric heating in the server room for dehumidification,
that only runs in the event of a solar surplus). The most important “consumer” is the AI server itself-here clocks
Fluxibri the arithmetic tasks so that they burden the network as little as possible. Fluxibri's software architecture is modular: an Energy Manager module takes care of measured values and
Device control while an AI orchestrator module manages the local AI services. Both
Communicate and make decisions based on given optimization goals (maximize
Self -consumption, keep an empty reserve for emergencies, etc.). The open architecture let themselves be
Integrating other sources without any problems - Sabine thinks e.g. about a small wind turbine or a
Heat pump, which Fluxibri could also control.
# ### Integration of Fluxibri
Fluxibri was seamlessly integrated into everyday NGO life. The NGO director and her team serve that
System via a web dashboard. There you can see energy flows at a glance (PV generation,
Storage charge, consumption in the house, network cover/feed) in real time. The AI component of
Fluxibri is accessible via a local API-this API was connected for the club chat bot,
So that website visitors can ask questions about environmental knowledge and Fluxibri’s locally hosted
Language model answers. Thanks to regular updates (Fluxibri draws model and software updates
From the community, e.g. via the Fluxibri Pull command) the AI remains up to date,
Without the club itself having to have large ML expertise. Maintenance & operation: The Fluxibrigenossenschaft offers its members aid - in this case volunteer technology enthusiasts at the community helped installation. Through the common cooperative, the NGO shares
Responsibility and knowledge with other operators: Sabine's team exchanges itself in Fluxibri7 8
Forum with a citizens' group in Bavaria, which has a similar setup. This common
Learning accelerates improvements. Finally, the NGO benefits through integration into a local
Energy community: Excess solar power could be delivered directly to neighboring projects in the future
Or are shared with others in a “community cloud” as soon as it is possible - Fluxibri is
Technically ready for this.
# ## Variant 2: SME (sustainability-driven
Workshop operator)
Persona & pain point
Thomas, in his early 50s, operates a metal processing workshop (SME) with 15 employees in
The surrounding area. As a sustainable entrepreneur, he already has LED lighting and efficient
Machines purchased. His pain point: the electricity costs for welding devices, CNC milling and
Compressors are enormous - especially the load tips when heavy machines start
the network costs high. In addition, his wholesale increasingly demands CO₂ neutrality in the supply chain.
Thomas would like to switch to solar energy and preferably also his own small
"Data center" operate to run CAD renderings and AI-based quality tests internally
Leave instead of using expensive cloud services. But he is unsure how he with volatile solar performance
Bringing the irregular workshop into harmony without disturbing production processes.
Problem
In the workshop, performance recordings of partly> 30 kW are incurred, but not continuously:
For example, all machines run for the start of production in the morning, some devices rest at lunchtime, in the afternoon
Lace for welding work. So far, Thomas’s operation of normal trade current tariff, including
Performance price. He has space on the hall roof for ~ 30 kWp PV, but without intelligent
Management could often remain unused (e.g. on weekends) or too slowly
react to machine start (peak continues to be from network). Another hurdle: during the day, if PV a lot
delivers, the need is high, but the ventilation and server also runs in the evening - there seems
No more sun. The central question: How can a SME solar power use maximum, load tips
Caps and at the same time do digital tasks locally? Thomas needs a solution that
Energy and IT optimized together and adapts flexibly to its craft business.
Solution through Fluxibri
Thomas has a 30 kWP PV system installed with 50 kWh of battery storage and trusted on Fluxibri
as a smart energy and IT manager. Fluxibri controls its workshop like a small microgrid:
In the morning at 7 a.m. before the employees come, the system discharges some battery if necessary to
Cover the base load (server, refrigerators in the break room) - so the network cover remains minimal. If
Fluxibri anticipated this at 8 a.m.
know typical usage times) and already fully charged the memory or in winter
Electricity provided from the network to cushion the start -up peaks. Load tips are smoothed,
by shooting the battery and not critical consumers are switched on.
For example, Fluxibri learned that the compressed air compressor (which must run periodically) did not precisely
to throw up at the same time as the large milling machine, but put a few minutes if the
Manufacturing it allows. This reduces the top cover by a good 20 % - which lowers network charges.
At the same time, Thomas’s office of the Fluxibri-Ai nodes, which fulfills two functions: it controls to
One of the energy, on the other hand, he provides AI services (such as a visual inspection system for
Product quality that is linked to cameras). These AI evaluations (e.g. picture recognition of
Welding seams) now take place locally on a powerful Edge server instead of in the cloud.
Fluxibri ensures that arithmetic-intensive AI jobs (e.g. training runs, simulations) then prefer
Running when the solar system delivers a lot of surplus - for example in lunchtime, if the battery is otherwise
would be full. Thomas refines the potentially excess solar power by useful
Calculation work. In the evening, when production rests, Fluxibri can also use idle times to e.g.
To carry out maintenance AI tasks as long as there is enough accurate reserve. The bottom line can Thomas
Cover over Fluxibri ~ 80 % of its electricity requirement itself, reduce loads and has one and has one
Locally operated AI platform, which makes it more independent of cloud providers. His operation will
become **greener and smarter**—a competitive advantage he also communicates effectively in marketing.
Computing
Let's assume that Thomas ’workshop consumes 50,000 kWh of electricity a year. The 30 kWp photovoltaics
The hall roof provides about 30,000 kWh/year. Without an intelligent system, it might be 50 %
Use of this directly (~ 15,000 kWh), feed the rest (because on weekends and during lunch breaks
Production rests). With Fluxibri, the self -consumption is successful through storage and load control
~ To increase 90 % of the PV production, i.e. use ~ 27,000 kWh itself. That covers a good half of his
Annual needs. With a trade current tariff of € 0.28/kWh, for example, it saves around € 7,560 per
Year of electricity cover costs. In addition, he avoids expensive load tips: before that he was one
Top load price for 70 kW calculated; Thanks to battery power and device management, Fluxibri presses the
measured tip maybe at 50 kW. Depending on the tariff, this can be relieved of a few thousand euros
Network charges mean. At the same time, its system generates feed -in revenues for the ~ 3,000 kWh, which
But go online (~ 240 € at 8 ct/kWh). On the IT page, Thomas expects: The AI inspection service,
Rented earlier as a cloud service for € 500 a month, now on-premise-the hardware had
Acquisition costs, but after almost 3 years, the opposite
Cloud fees. In addition, his production data remain internal. Overall, the example shows: Despite
High initial investment (~ 50,000 € for PV+memory+Fluxibri server) reaches one
Amortization in under 7 years, followed by significantly lower operating costs. The combination of
Energy savings and noise subscriptions are increasing its profit margin, which in one
calculated craft can be decisive.
Funding opportunities
Various funding instruments are available for small and medium -sized companies (SMEs). First
Thomas benefits from the same tax relief as private individuals: PV systems up to 30 kW
On commercial properties, income tax is freed and can be net thanks to 0 % VAT
be purchased. There are also specific programs: the federal KfW bank
offers low -interest loans, e.g. Program 270 "Renewable Energies - Standard" for PV, memory and
Warmth that companies can also use. Many federal states have their own
Grant programs for commercial storage or load management. So Thomas received for his
Battery memory a state subsidy (NRW temporarily promoted commercial storage with up to € 200 per
kWh capacity). In addition, investments in energy systems in the tax are used as a depreciation - since
In 2023, certain climate -friendly investments can even be written off immediately, which the
Tax burden lowers in the purchase year. Bundes funding for
Energy efficiency in the economy (EEW): SMEs can have a grant for measures
get that increase energy efficiency. Thomas ’Fluxibri system falls underneath because it
Optimized self -consumption and operates load management. For example, he got a 30 % grant on the
Expenditures for the energy management system within the framework of the EEW. Pro tip: Funding should
can always be researched and applied for at an early stage. Thomas has one before the implementation
Energy consultant consulted with him a financing concept created from grants,
Own funds and KfW credit. So the financing of his project was solidly set up, and he was
Created all available grants.
Technical implementation
In Thomas ’workshop, Fluxibri was configured a little differently than with the NGO to the industrialist
To meet requirements. On the hardware there is a three-phase commercial exchange and a battery storage with a high C rate (i.e. it can do a lot of performance at once
Submit, important for tips). The Fluxibri server is a robust 19-inch device in the control cabinet,
With special interfaces for machine control. Operating data is used via MQTT and OPC UA
the CNC machines reported to Fluxibri-so the system "knows" when Machine X has its cycle
has ended and the compressor for cleaning could start. Interfaces: Fluxibri integrates
With the existing building management technology. Digital electricity meters measure consumption to the
Sub -distributors (e.g. separately for the welding devices). The Fluxibri software combines this data and
Control via a control module of load shooters or relays that delay certain consumers
can switch on. For example, the large air compressor received a smart shooter, the Fluxibri
may exaggerate: instead of starting immediately, if pressure falls, Fluxibri can start a few minutes
Keep if it is unfavorable. Of course there are security limits - Fluxibri always pays attention to the
Requirements (e.g. the pressure must not drop below minimum). Architecture: The AI-Tasks (image analysis
the quality control) run in a separate docker container on the Fluxibri server and
Communicate locally with the machine control to take pictures. The Edge-Ki module is with
coupled to the energy module: Before it accuses large GPU calculations, it asks at the
Energy manager on whether enough PV power is available or whether the battery is sufficiently loaded to
to bear additional consumption. So it is avoided that a AI process pulls the battery empty,
While a machine needs electricity at the same time. As a result, the electricity system and digital work work
System hand in hand. The technical depth of this integration can also be seen in the fact that Fluxibri in
Workshop network owns your own algorithms for load compensation: for example a AI model that is out
Last consumer patterns from Thomas ’company learned to create forecasts. Such
Predictive models are the core of the technical implementation - they make Fluxibri more than just one
if-thhen control. Instead, the system acts forward (e.g. “based on weekdays
And weather will come less PV from 11 a.m., so now protect battery ”).
# ### Integration of Fluxibri
Fluxibri was integrated so much for Thomas and his employees that the operating sequence hardly
changed, but noticeably supported everywhere. A display in the workshop shows in real time how much
Solar power is currently flowing how full the memory is and whether network current is being pulled. This
Visualization even increases motivation in the team: The employees report that they are trying
To put particularly energy -intensive work steps on the sunniest times, what Fluxibri then
confirmed by displaying less network content. Taken into account in production planning
Thomas now also energy-with the help of Fluxibris: He can look in the ERP system when
Experience has shown that a lot of solar surplus is to be expected (Fluxibri feeds a kind of "greener electricity calendar") and plans flexible orders accordingly. The AI components also integrate:
The test camera system runs unnoticed in the background, but delivers after each workpiece
Automated a test report - beforehand, an employee had to load the pictures into a cloud and beforehand
Wait minutes; Now it works immediately because the computing power is available on site. IT maintenance:
Thomas’s external IT service provider received a training course from the Fluxibri team to get the Edge server too
look after. The cooperative provided documentation and community support, which helped
To master initial hurdles. So Fluxibri has become a fixed element of the company, almost one
Additional "employee", which optimizes 24/7 the energy and processes data. The integration into
Team also manifests itself in the fact that Thomas briefly in the team meeting every Monday
"Energy report" introduces - thanks to Fluxibri, it can show how much CO₂ and costs the last week
were saved. This creates awareness and pride for everyone involved.
# ## Variant 3: Home Office/Balcony (remote worker with
Balcon power plant)
Persona & pain point
Anna, 35, works as a software developer from her rental apartment in Hamburg (home office). She
is technically affin, has its own server hardware for development projects and a gaming PC-yours
Power consumption is above average despite single balance. Pain point: the
Electricity exposure explosion 2022/23 has almost doubled its additional costs. At the same time, she bothers that her aii experiments (e.g. machine learning model training) eat a lot of electricity and thus indirectly
could be in a climate -damaging one. As a tenant without her own roof, she only had to get green electricity for a long time.
But since 2024 it has been able to use a so-called balcony power plant-a mini-PV system on
Balcony railing. Anna's problem: The PV performance (max. 800 W) only covers part of their needs, and
There is often electricity if it does not need it (during work the laptop only loads 60 W anyway). How can
Get you more out of the small solar panel? Anna also experiments with large voice models
And reluctantly wants to enter open api-keys in foreign clouds-she wants local Kirese tours, but wonders whether this is practical in her apartment.
Problem
A balcony PV system produces perhaps 600 kWh of electricity per year-approx. 10–20 % of Anna
Consumption. Without memory, excess in the afternoon goes into the net (for which you hardly pay any remuneration
Receives), and in the evening it has to pull network current. A battery memory for such a small system is
It is costly and difficult to install in the apartment (space, weight). Anna IT loads also has
Like the training of small AI models that are currently running around the clock and pull electricity, whether
Sun is there. So the Pain-Point is: How can Anna optimally use her mini-energy source and yours
Bring the computing -intensive activity into harmony without loss of comfort? In addition, everything must be compatible with the tenant (no conversions except the panel assembly).
Solution through Fluxibri
Anna's Setup: an 800 W balkonor plant (2 modules) on your south-facing balcony, supplemented by a small one
Battery storage (0.5 kWh) in the form of a "smart" socket strip with integrated lithium battery.
In addition, a Fluxibri-home device-a rough-sized minierever-which is a energy and AI manager
acted. Fluxibri Home was specially developed for such mini installations and is quasi plug-Andplay: Anna brought the box into the home network via WLAN and the plugs of the largest consumers in
Smart WLAN sockets. Now Fluxibri takes over micro-management: if the
Sun laughs and Anna is currently in a meeting (laptop on battery), Fluxibri invites the little one
Full socket battery. Your refrigerator and WLAN router run constantly anyway-Fluxibri covers
whose base load of ~ 100 W completely with solar power during the day. AI integration: Anna has on the
Fluxibri-Home run a slim AI modeling body (an open source LLM in quantized form,
Sufficient to complete local code or offer chatt-like help). This model
If, for example, 150 W. Fluxibri is required when calculating the use as follows: Routine training jobs or upgrades
The model is primarily executed when there is excess solar power. When Anna
Take breaks during the day, Fluxibri recognizes low loads and may start a planned AI job instead of
to feed the electricity online. Should Anna spontaneously start a larger AI run (e.g.
Fine tunes of a model), Fluxibri checks the memory and network cover; For example, it can suggest
To move the job until the next sunny morning - or at least reduce performance,
In order not to immediately vacuum the house battery. Anna, of course, keeps manual control and can
Prioritize at any time, but it finds the recommendations helpful. Through Fluxibri she succeeds, over 80 %
To consume your solar power yourself-either directly or delayed by your mini battery
and use. Your home office PC pulls significantly less from the net than before because many
Run backgroundtaks now solar-optimized. She also enjoys comfort, a local AI assistant
to have that is also available offline (for network disorders).
Computing
Hamburg is not the sunniest place, but even here Anna delivers 800 W system-accepted
South balcony, good orientation - around 600 kWh per year. With a current price of 35 ct/kWh
this corresponds to a maximum saving of ~ 210 € annually if each solar power generated
also replaced a network cover. Without Fluxibri this would hardly be reached, since there is a lot in real operation
Netz would go. According to experts, Mini-PV “between 10 and 20 % of the annual
Save electricity costs ” - In Anna's case, that would be ~ 15 % of 3,000 kWh of annual requirements, ie ~ 450 kWh
or ~ 160 € savings. With Fluxibri, Anna gets more out: by automated
Consumers put on the sunshine (e.g. your e-bike now loads instead of lunch), she increases the
Degree of use. Her little battery also allows her to do the evening broccoli with during the day
Cooking saved solar power. Realistically, it can use ~ 500 kWh itself, ie ~ 175 €
Save - almost 80–85 % of the solar yield flow directly into their devices (the rest are
Conversion losses or minimal feed -in). In addition, she saves Cloud subscriptions: Your local body of the body, for example, substitutes an online coding assistant that would have cost € 20 per month
Year). The additional consumption by the AI server is covered by solar, so this saving is real.
The investment was manageable: the balcony power plant cost it € 600 (including everything), the Fluxibrihome package € 300 and the Smart Battery socket € 200-together ~ € 1,100. Thanks to urban
Funding program was given € 150 for the balcony power plant (e.g. Hamburg pays 2024 such
Bonus to tenant). In addition, ~ 19 % VAT accounted for what was deducted directly when buying.
It effectively paid ~ 800 €. Your annual combination saving (~ 175 € electricity + 240 € cloud) of ~ 415 €
means that the system pays off in under 2 years. Already after the first summer with
It was noticeable for many hours of sunshine: the additional payment on the electricity supplier was minimally. At the same time
Anna enjoys tracking her energy data and seeing how every sunny day hers
provides personal “energy transition”.
Funding opportunities
Private consumers such as Anna now benefit from a number of relief when entering the
Solar supply. State funding: VAT on balcony PV has been eliminated since 2023,
so that purchase prices are net ~ 19 % cheaper. Many federal states and municipalities have
Subsidy programs on top: For example, Berlin, Mecklenburg-Western Pomerania, Saxony and always
More cities the purchase of balcony power plants for tenants with amounts between 50 and
500 €. Anna made use of this and applied for the maximum subsidy of her city.
Some of them have to make the application before buying - that was noticeable. In addition, there are none
EEG bureaucracy for mini-PV: Thanks to the Federal Government's solar package I, systems up to 800 W only have to
Simplified with the Federal Network Agency, no longer with the network operator. The
makes the company a significant easier. Should Anna feed excess, she could theoretically one
Receive feed -in tariffs - however, it is hardly worth it because a two -style counter and
Formalities would be necessary, which is usually uneconomical in balcony systems. She decided
Therefore, to waive a feed -in tariff and instead to optimize everything on personal consumption
(What Fluxibri supports). There was no specific support program for your battery storage
(Most grants focus on the PV modules itself), but it benefited indirectly: the regulation
The zero tax rate also applies to permanently installed power storage in connection with PV - in
Your case was an accessories, but the “socket battery” was favored in the overall package.
Future: Some federal states are planning further incentives, such as tax credits for proven themselves
used solar power. Energy suppliers also sometimes offer bonus payments for fed -ups
Tenant current. Anna keeps an eye on developments. For now she has minimal bureaucratic
Expensive effort will receive solid financial support that starts your own electricity production
made cheap.
Technical implementation
The technology in Anna's apartment shows that even on a small scale AI and energy management
can play together. Your balcony power plant consists of two solar panels of 410 W and one
Micro-inverter, which feeds directly into the socket. Fluxibri-Home measures the current flow with one
Smart intermediate meters (a small sensor in the fuse box records the PV feed-in current).
In addition, she has a smart multiple socket with battery for her computer workstation: this
acts as a mini-USV (uninterruptible power supply) and can save ~ 0.5 kWh-enough,
to operate a lamp light or router for 1–2 hours in the evening. Fluxibri controls this device via WLAN
by means of an open API that the manufacturer offers. Software: The Fluxibri-Home software runs on
a Raspberry-Pi-like board. It contains a lightweight energy management module and
An optional AI module. Anna activated the AI module and a pre-trained German
Language model (~ 3 trillion parameters) stored in quantized form, which on the small device
just like that. This serves as a private chatbot/coding helper. Control: via Fluxibri app has
Anna defined priorities - e.g. "keep 20% battery capacity free for emergencies" and "if
Solar> 300 W excess, start Ki-Job X ”. These rules can be generated manually or automatically
his (Fluxibri suggested certain settings that she could take over). Energy flows: on
Sunny day the current flows from the inverter to the ongoing consumers (refrigerator, router
etc.). As soon as there are more than ~ 100 W excess, Fluxibri switches for e.g. Anna's electrical
Warm water boiler in the bathroom over a smart socket (it has permission from the landlord, that
to be operated) - that uses again ~ 300 W for 10 minutes to warm up water, which was otherwise in the evening
would happen. If there is still surplus, Fluxibri charges the small battery pack. **Edge operation of the AI module:** it is linked to the energy manager but configured
to keep essential processes running even offline should the energy module fail.
Anna wanted to make sure that her system would not become "dumb" if a sensor glitches.
Fluxibri has planned this edge operation right from the start-local AI continues to run independently, if necessary with
reduced power consumption if energy control is missing. Overall, the technical implementation is
Minimally-invasive: No interference with the house installation (the balcony verter has a NA protection socket),
Just a few smart plugs. So everything remains legal in the rental frame, which consciously supports Fluxibri (all
Components are VDE-compliant and permissible, the software takes into account the 800 W feed-in boundaries
strictly).
# ### Integration of Fluxibri
Fluxibri-Home integrates almost playfully in Anna's everyday life. You can use a mobile app at any time
See the status: In the morning with coffee, she looks at the cell phone and is happy when the app reports
"Battery loaded 100%, use solar power now - maybe start the washing machine?" Actually uses
Anna The recommendations provided by Fluxibri: The app provides information such as “good solar forecasts
Until 14:00 - ideal to use the oven today at noon instead of only in the evening. ” These tips are based on
Local weather data and a AI algorithm who tries to get to know their everyday consumption.
Anna feels this as added value, it has made its use of energy more conscious (gamification elements in the app - e.g. "today used 90% solar power - motivate new achievement!"
additionally). AI assistance: Anna uses her private chatbot directly on the laptop via a local
Endpoint. It enjoys the speed because inquiries do not have to go on the Internet. The
System answers even when the internet hooks - what gives it a feeling of real autonomy.
Feeling sustainability: The integration has an effect on several levels: Practically saving Anna
Money, but emotionally there is also the feeling of self -efficacy. She literally has that
Rowing in your hand, when your AI model runs and where your electricity comes from. This digital sovereignty
Little is very satisfactory for them. She has already infected her friends and neighbors - there was
common sessions, where they operated Fluxibri-controlled waffle iron at lunchtime
Solar power to "consume" delicious. In short, Fluxibri has firmly established itself in Anna's living environment. The
System runs stable, updates automatically come from the cooperative community. Anna plans as
Next, to exchange ideas with other Fluxibri home users in an online meetup to have tricks
to learn how to get more out (e.g. automated transmission of excess
Solar energy in a cloud compute task-there are already projects, excess electricity
to use folding@home etc. to calculate). This integration into a community of
Like -minders are a bonus for Anna: Energy and AI are becoming a joint playground, what
goes far beyond mere saving money.
# ## Variant 4: Retrofitting (existing system with Fluxibri
optimize)
Persona & pain point
Karl, 60, is the owner of a rural guest house in Bavaria, which he built in 2004. At that time
As a pioneer, he installed a 10 kWp photovoltaic system on the roof, which has a high for 20 years
EEG remuneration of 50 ct/kwh. Pain point: This remuneration expired in 2024 - well now
Karl receives practically nothing for feeding (only the stock market price of ~ 7 ct). At the same time
The electricity costs for the house increase (it now operates charging stations for e-bikes of its guests). He now wants
Use as much of its PV current as possible instead of giving cheap online. But the old system has
No memory, and the control is outdated (pure feed -in operation). Karl is looking for one
Retrofitting solution that makes its old system "Smart": retrofitting memory, integrating AI control
and, if necessary, integrate other consumers (heating rod, heat pump) intelligently. In addition, Karl vom
Concept Energy Sharing belongs - in perspective he would like to be his excess solar power of the
Offer neighborhood, but a smart data platform should be available. His
Challenge: He wants to get the maximum from an existing infrastructure without new
to buy.
Problem
The starting point: 10 KWP PV from 2004, still in good shape, but old inverter (Reiner
Full feeder). No battery. The guest house has irregular consumption - little during the day (if
Guests on the way), more in the morning/evening (cooking, hot water, light). So far, solar power has been going
100 % on the net during the day, and in the evening everything came off the net. Now that the remuneration falls away, this is
Model nonsensical - but simply switching to self -consumption requires conversion: a new one
Inverter with feed management, possibly battery, intelligent switching. Problem:
Retrofitting must be compatible with the inventory. Karl also wants the legal framework
Consultation, i.e. the system now re-register as a self-protection system in the market master data register etc. and
He wants the integration of new technologies: he considers a wall box for the guests' electric cars
Install and maybe a small wind turbine for the winter. Ideally, all of this is supposed to
Central system can manage - and Karl hears that Fluxibri promises exactly such modularity.
Solution through Fluxibri
Karl decides to use Fluxibri as a retrofit kit. First he exchanges the old one
Inverters from a modern hybrid model that can support battery storage. He adds
Add a 15 kWh battery storage in the basement. Then Fluxibri comes into play: instead of the expensive
It installs proprietary energy management software from the inverter manufacturer
Fluxibri-Edge device that communicates with all components. Fluxibri takes over the direction
The inventory PV plus new battery and future extensions. Sensors are clamped to the main distribution in order to measure the overall reference/feed-in. The special thing: Fluxibri
can fall back on historical data here - Karl meticulously has the income and consumption of the
documented last years. He feeds this data in Fluxibris AI module, which is a good picture
gets how the PV system works over the year and how the house consumption (depending on the guests) fluctuates.
Operation: After the changeover, PV current now flows into the house. Fluxibri controls the batteryemand management: on sunny days the memory is full at noon, then Fluxibri is controlled
Excess online - but it tries to find consumers: e.g. Karl has a heating rod in
retrofitted its 300 liter hot water tank, which is switched on via Fluxibri during excess
becomes (power-to-heat to save oil). So the formerly "worthless" surplus current becomes valuable
Warmth for the guest showers. In the evening, when the guests return, Fluxibri unloads the
Battery storage into the house network, so that no network current is often required until 10 p.m. Only in long
Bad weather phases must be obtained from network electricity - and here Karl is planning the
Community: He could come together with the neighboring yard, which is a small wind generator
has, and exchange electricity via energy sharing. Fluxibri is prepared for this: it is already logging
Now every energy flow digitally and could this data to a blockchain-based
Deliver the billing platform as soon as legally permitted. Fluxibri also integrates with Karl Ein
Simple prediction ki: Since the weather and the booking situation of the guests are in the system (Karl connects
Fluxibri with its online booking calendar via API), the system can forecast, for example: “Next
Weekly many guests come, prepare memory differently ”or“ Morgen Sturm, possibly PV from
Retermine protection reasons if necessary ”. This smart retrofit solution turns a 20 year old
Solar system A state-of-the-art, AI-based energy system that is compatible with extensions
(Karl plans to buy the wall box, in which knowledge Fluxibri will also manage).
Computing
Before: Karl fed ~ 10,000 kWh/year fully online and got 0.50 € = 5,000 €/
Year. After the EEG funding expired, he would now only have a market price ~ 0.07 €/
KWh received, ~ 700 €/year - a drastic loss of revenue. At the same time he pays for his
House current (approx. 6,000 kWh/year) about € 0.30/kWh = € 1,800. So without a change he would have € 700
Insert income, however, € 1,800-he would have to add € 1,100 out of his own pocket to
to cover its electricity requirement, despite PV on the roof! After the conversion with Fluxibri: Now he uses
primarily the PV itself. Assuming that it can consume 6,000 kWh directly/in the battery (i.e. exactly
His annual requirement) - He would no longer have to buy this 6,000 kWh, which saves ~ 1,800 € annually. To
The surplus remain 4,000 kWh, which bring ~ 280 € each. Sum savings/intake =
~ 2,080 € per year. This was opposed to investments: new inverter ~ € 2,000,
Battery storage ~ 10,000 €, Fluxibri system ~ € 2,500, other (heating rod, sensors etc.) ~ 1,500 €,
Total approx. 16,000 €. Because his old system has already been written off, Karl was able to
Investment grant funding (see below), e.g. 30 % grant on the memory.
Let's say, it cost him net € 12,000. With € 2,080 savings per year, one results in one
Refinancing in ~ 6 years. In addition, Karl saves on **heating oil** because hot water is now produced electrically in summer
from surplus power—these benefits are hard to quantify but clearly positive (perhaps
300 € less oil a year). The invoice would also continue to acquire electric car
improve (more self -consumption). Even in the worst case (many rainy days, a little more
Network cover) would drive much better than without adaptation. It is important: the retrofitting has from
an impending cost factor (no longer funded PV) again made a source of income and
converted him from a complete tone to self -catering.
Funding opportunities
Retrofitting existing systems often falls under general support for memory and smartgrid technology. In Karl's case there was BAFA funding for the battery storage (as part of a
Climate protection program for rural areas received € 250 per kWh of storage capacity, capped until
10 kWh - that was € 2,500 subsidy). He was also able to use the conversion to self -consumption
Use EEG-NEUGEGRATIONS: Systems of up to 30 kWp have been on the EEG surcharge since 2021
Self -consumption freed and since 2023 also applies to retrofitting the zero tax rate as long as the
Annual residential building is. Karl's 10 kWp falls underneath, i.e. he did not pay sales tax
Inverters and memory and will not have to pay any earnings tax on his own consumption in the future
Taking off-the legislature has expressly clarified in order to relieve such post-EEG systems
. There are also special programs in Bavaria: e.g. "solar bonus" of the state government, where
Operator of transported old systems get a bonus when installing memory and
Make self -consumption. Karl received a unique premium of € 1,000. Not to be forgotten: KfwKredit with repayment grant-he financed the retrofitting via a KfW loan 270, whereby the KfW
issued a small part because the memory is useful. In the future, Energy Sharing Communities could find out further funding if Karl founds an energy community with neighbors
(The EU rules expect such mergers to be privilege). In any case, his Fluxibris system makes it “ready” for it. Summa Summarum could combine Karl by clever
From subsidies, the investment costs significantly reduce - a good 30–35% came as grants/
Additional effects together. His project is also economically attractive.
Technical implementation
In the technical implementation of the retrofitting, the focus was on old and new components
to connect seamlessly. The new hybrid inverter was on the existing PV strings
Connected, and a backup switch integrated, so that when the network failure, the guest house as an island network
can be supplied by the memory (important for emergency lighting, etc.). Fluxibri communicates with the
Inverters on its LAN interface and Modbus protocol to load loading and
To check out the performance values and set off the setpoints (e.g. "Laden battery now only with X KW"). The
existing electricity meters in the house (an older EMH metering device) were carried out by digital
Counters replaced that measure the balance of how much electricity is fed into from the network.
Fluxibri reads these values every second. Integration heating rod: The hot water boiler now has one
Radio-controlled heating element that Fluxibri controls via Zigbee radio as soon as overproduction is recognized
becomes. The highlight: The heating element has 3 power levels (1kW, 2KW, 3KW) and Fluxibri switches the appropriate, fitting,
To call up excess as precisely as possible without pulling something out of the network - a fine granular
Steering. Altdat data input: It is particularly innovative that Karl’s historical earnings data (2004–2023) in
the system incorporated. Fluxibri offers a data import feature; The old CSV files of his
Solar systems monitoring were read. A AI model uses this data to
To coordinate the yield forecast on the system (so seasonality and aging are degradation
Considered what the usual weather APIs do not deliver alone). Modular architecture: Fluxibri’s
Modular concept shows that Karl is already testing: For example, it has installed a Lorawan radio sensor on the roof, which measures the panel temperature and radiation strength. This
Sensor feeds data in the Fluxibri system, which thus predict the current PV performance even more precisely
can - very useful, especially with partial clouds. Also the planned wall box: the manufacturer offers
An API, Fluxibri has a plugin ready to control charging power after excess. So technical is
Match that old and new merge. EDGE operation is not a gimmick here, but essential:
If the internet fails (not so rarely in the rural area), Karl’s whole system runs
Continue more self -sufficient - included in the island ability. Fluxibri also coordinated the network circuit: at
The inverter separates the house from the public network (for security reasons), the inverter separates the house failure
Fluxibri recognizes offgrid mode and adapts control strategies (e.g. battery does not discharge too deep to
To keep reserve for emergency power). All of this was tested in advance. After a few fine adjustment
(Parameter optimizations by the community: A Fluxibri forum member gave the tip that
Battery loading algorithm switch to "weather -dependent" instead of fixed what Karl did) runs
Technology robust.
# ### Integration of Fluxibri
Karl’s everyday life in the guest house was more pleasant with Fluxibri. First he noticed: the
Comfort of the guests remained fully guaranteed - hot water, electricity, everything there, only now with the good
Feeling that it is solar power. He also communicates this aggressively: an information screen in
The entrance area shows the guests live the PV production and explains “This house is intelligent
Renewable energy operated - thanks to Fluxibri ”. The feedback from the guests is positive; some beeches
Precisely because of this sustainable profile with him. Operation: Karl himself controls the system primarily
via web-dashboard. For example, he can set manual priorities there (“on very cold days of heating rod
Leave out, dear battery for electric heating in the evening ”). But mostly it leaves the AI system simple
work. He is happy about notifications - Fluxibri sends him a weekly
Summary: “This week reached 85 % self -sufficiency, 200 kWh in battery, 50 kWh heat storage,
30 kWh network taken. " He would never have known so detailed where his electricity flows.
Integration into the village environment: Karl was able to pass on part of his knowledge to two neighbors,
that have similar old systems. Together they plan to a renewable energy community
found. Through Fluxibri’s data, you can transparently display how energy would be shared. She
are on the pulse of the energy transition: EU guidelines encourage such communities and
It will soon be legally possible that e.g. Karl’s excess lunch solar power directly the farm of
Next door cared for, without detour via the supplier. Then Fluxibri would practically become one
Local Smart Grid Cloud mutate, which coordinates several households. This future is in the house
Already noticeable: Karl tested on a small scale - he promptly gave his neighbor a WLAN socket that switches Fluxibri when there is excess (currently it is moving over electricity
Netz, but simulates what direct delivery would be). The neighbor saw: his freezer ran exactly that
Right times on high performance. This experiment inspires everyone and shows the potential.
Summary: Fluxibri’s integration in Karl's existing system is an example of how to use it with
Digital intelligence and some hardware upgrade old systems make fit for the next decade. For Karl
Personally, it means financial discharge, technical modernization and the good feeling, pioneer
To stay-he used to be a solar pioneer, now he is a AI energy pioneer in his region, and is Fluxibri
His reliable partner.
Appendix
Legal framework (DE, AT, CH, EU) ...................................
Germany (DE): In Germany, the Renewable Energy Sources Act (EEG) forms the central
Legal framework for feeding and remuneration of green electricity. Small PV systems enjoy today
Extensive privileges: systems up to 30 kW have been on the income tax since 2023
Freezing revenues. In addition, the EEG surcharge (a levy on self-consumption) already only
2021, so that self -consumed solar power is no longer burdened. Since the “solar package
I “(2023) are permitted to locate PV systems up to 800 W and reduced by the reporting effort-
Registration only necessary with the Federal Network Agency, not with the network operator. In addition, was
the tenancy law adapted so that landlords only in the installation of balcony power plants in
Exceptional cases may prohibit. In summary, the citizen promotes the citizen as an energy generator:
Bureaucracy reduction and tax incentives should make participation easier. At the same time, the EEG regulates
Further feed-in tariffs-whereby new PV systems in DE are preserving moving market bonuses today (at 8–
10 CT/kWh for small systems). For operators like Karl with old systems, there were transitional rules: post-Eegstrom may continue to be fed into the network, but at free market prices; Many providers offer
here follow -up contracts. There are (yet) no specific laws for AI in the AI page
Energy sector, however, general data protection and IT security law also applies here. Important: If KIS systems control network -relevant, you must have the requirements of the EnWG (Energy Industry Act)
Fulfill - e.g. in the area of load control (§14a EnWG for controllable consumption facilities). In the
Practice work Fluxibri installations, but usually behind the counter (internal customer system) and move
thus in a largely regulatory -free space. The relevant in the network -related control
Guidelines (VDE-AR-N 4105 for feeders, 4110 etc.) primarily affect the hardware (inverter)-
Fluxibri ensures that e.g. at 70 % feed limit (rule for <25 kWp systems, the maximum
70% of their nominal output may be met. Topics such as occupational safety are too
Note: In commercial companies, AI energy systems must be the technical systems
are operated as securely (e.g. EMC regulations, CE marking of the components).
Fluxibri as a software is open source, but the composite system must apply
Correspond to electrical engineering law. Here often helps when a registered electrician makes the acceptance.
Austria (AT): Austria has been implementing the Renewable Expansion Act (EAG) since 2021
European Clean Energy Package Contributes in National Law. Particularly relevant: that
EAG creates the framework for renewable energy communities (Eegems) and
Citizens' energy communities (BEG). Simplified citizens, SMEs and communities
Connect to create, consume, store and to create energy together
sell . The sewing criterion is important: members of a renewable energy community
must be connected to the same local network (low-voltage or medium-voltage range)
. At promotes such communities through EAG - §80 EAG, e.g.
50% of the electricity produced within an EEGEM and not self -consumed.
Practical this means that feeding a community PV project can be similar to classic
Singing tariffs are promoted if at least half are divided locally. For individual systems there are in
At still investment funding (e.g. about the climate and energy fund): grants for PV
And memory are awarded in quotas. In 2023, Klein-PV was also tax
more attractive: up to 12,500 kWh of feed -in annually are tax -free (an allowance, the ~ 5 kWp
System corresponds). In addition, AT has (temporarily) reduced the VAT for PV systems to
Push expansion. For AI in the energy system, AT pilot projects (e.g. as part of the FFG research promotion), but it is only indirectly reflected in the law, as in DE - for example in DE
Network codices that regulate forecast and control. Worth mentioning: the e-control (regulatory authority)
observes the use of AI in network operation, but as of 2025 there is no AI-specific regulation.
Important for Fluxibri users in AT: If you found a community, you have to choose a legal form
(Cooperative, Association, etc.) and make sure that the main purpose is not a financial profit,
but ecological/social advantages - this is congruent with Fluxibris
Cooperative philosophy. Incidentally, AT also allows virtual power transfer in the
Building: so -called "partial communities" (merger of several parties to form a common
Creation, similar to the CH model ZEV). Here can generate quantities via smart meters
be assigned. Fluxibri could serve as a data technology distribution point in such scenarios.
Switzerland (CH): Switzerland is not a EU member, but has its own progressive regulations. Since 2018
the CH knows the merger for self -consumption (ZEV). Several parties (e.g.
Rental apartments or neighbors) can join in to produce together
To use the solar power directly without billing via the public network tariff. The ZEV enables
in particular landlords to sell the solar power to tenants (at cheaper conditions than
Network current), which was not possible before. New (decided in 2024) it will be two new variants from 2025
Probably virtual zevs that apply not only within a property. That is, the
Switzerland opens the model towards energy communities similar to the EU (where participants are not mandatory
must hang on the same transformer station). CH relies less on feed -in tariffs
(The cost -covering feed -in tariff KEV was replaced by tenders) and more
Top compensation: There is e.g. an investment contribution for PV systems (one-off tariff EIV, for example
20–30% of investment costs). Memory is sometimes encouraged. Relevant for retrofitting:
In 2023 the CH voted on a new energy law (StromVG revision), which was relieved for
Self -consumption and the obligation to make smart meters. So all larger recipients should be
Smart meters have what fine granularity for models such as Fluxibri creates. The CH has a
National strategy ("Swiss Energy Strategy 2050"), which also emphasizes digitization, but there are hardly any concrete Kivor fonts. The ZEV rules are particularly important for Fluxibri in CH: a ZEV is legally
mostly a simple society or cooperative; Fluxibri could be their internal
Support the billing system. Important: In the ZEV you have to define a distribution key - whoever gets
how much solar power assigned. Here a AI can operate optimization (e.g. distributing fairly as required).
Legally, however, it must be ensured that the billing is transparent and verifiable (VNB and
Regulator must not determine the disadvantage of ZEV participants). A challenge in CH
It used to be that at ZEVS the surplus current is completely given away from the local supplier
became; However, ZEVs can also operate a battery memory together to
minimize. Overall, the legal framework in CH moves in the direction of “Energy
Communities Light ” - and Fluxibri fits into this gap as a tool.
European Union (EU): At the EU level, two guidelines set the tone: the Renewable Energy Directive (Red II/III) and the electricity market guideline (IED) as part of the Clean Energy Package
. The concepts of Renewable Energy Communities (REC) and Citizen Energy
Communities (CEC). All Member States has been applied to this
To transfer community models to national law (see AT, DE above). Core element: citizens and
Local actors should be allowed to participate in energy supply without discriminatory hurdles. So
in Red II Art.22 that Recs have the right to produce renewable, consume, too
Save and sell, and the members must be near the projects. Cecs (after
Iemd) can even act every form of energy, not just renewable, but must primarily
be -oriented. The EU demands that network operators have to cooperate:
Energy communities are said to have appropriate access to networks and free of discrimination
be treated. A sensitive topic is the network cost share - check many countries (like AT in
§16d elwog it provides) whether the communities are sufficient in system costs, so that
others are not disadvantaged. Regulation in EU is also created for smart grids and data:
The EU regulation on data access in the energy sector (is expected to come in 2025)
Standardize how smart meter data are exchanged-relevant for AI systems such as Fluxibri that
Ideally, can address standardized APIs. As far as AI is concerned, the EU works on the AI Act
(Planned Ordinance on AI regulation). Should Fluxibri be considered a AI system, e.g. critical
Controls infrastructure, it could be classified as a "high risk ki" and meet certain requirements
must (transparency, risk assessment, etc.). The AI Act is not yet final, but in the energy sector
If you observe this. In the research area, the EU supports numerous projects for microgrids and AI
(Horizon 2020/Europe programs) - more in the appendix "Research State". Summarized:
EU law drives the democratization of energy strongly, which exactly the thrust of
Is Fluxibri. However, national implementations must be waited for; De e.g.
Energy -amiceless still need to catch up (so far "tenant electricity models" as a forerunner have been there
and planned "energy sharing" changes in the EEG 2023 not yet fully implemented). Fluxibrin users in the EU can hope for simplified permits if they
build up communal AI-controlled microgrids-the EU Commission emphasizes that such
Projects should be treated preferably to strengthen citizen acceptance and participation.
Economic foundations: EEG, tax treatment, return .............................................................
EEG remuneration and self-consumption: The business model of small producers has in the last
changed two decades. In the past, the feed -in tariff was in the foreground - high, state
Guaranteed tariffs made PV systems attractive as an investment (returns around 5–7% were common).
Today, remuneration is significantly lower, so that self -consumption became an important adjustment screw.
Economically applies: every self-consumed kWh replaces a reference KWH (~ 0.25–0.40 € value, depending on
Tariff) and is therefore usually more valuable than the feed -in tariff (only ~ 0.08–0.10 €). Therefore optimize
Systems such as Fluxibri to maximize your own needs. A calculation example: a 5 kWp PV system in
De generates approx. 5,000 kWh/year. Full feed -in would bring around € 400 proceeds at 8 CT/kWh. Full of
Self -consumption (theoretical) would mean savings at 35 ct/kWh ~ 1,750 € - over
worth four times more. In practice, mixed calculation arises, but the tendency is clear: high
Self -consumption share = key to the return. The EEG 2023 therefore even set incentives:
Systems up to 10 kW receive almost 8 ct for surplus feed, 10–40 kW ~ 7.5 ct - whoever more
feeds, gets less minimally. In the case of small PV (balcony), the remuneration often does not apply because of
Effort, so only savings count here.
Tax treatment: The annual tax law 2022/23 has simplified DE massively: PV systems up to 30 kWp (on family home or trade) are released from income tax (profit from
Operation = 0 €, hobby fiction). This takes on operators, e.g. the tax office
To submit a profit determination - “Nobody has to go to the small solar system alone
Tax advisor ”. Also for existing systems <30 kWp this applies retrospectively from 2022. VAT:
§12 (3) UStG brings 0 % VAT to the delivery and installation of PV systems (including storage) from 2023[^5].
In fact, this is a state “immediate discount” of 19 %. Companies can also deduct input tax
assert (if over 30 kWp and therefore VAT occurs), but mostly you just stay net.
Commercially operated larger systems (e.g. 100 kWp on the factory roof) are normal taxable,
However, they benefit from depreciation: linear afa over 20 years (5% p.a.) is
Standard, sometimes degressive afa or special depreciation possible in 1,1 (up to 20%) - thereby
Investment capital becomes taxable faster. Battery storage is considered part of the PV system,
If installed at the same time, otherwise as an independent asset (AFA IDR 10 years). Grant
(Grants) reduce the deductible costs accordingly. In AT: Here analog was a
Income tax exemption introduced (up to 12,500 kWh feed/year tax -free) and VAT
PV reduced from 13% to 0%. CH: Entry ferthies are tax -free in CH (since iDR is considered a price,
not income), however, you have to start as a monetary advantage, but it
gives cantonal differences. Overall, the tax favor in D and AT has the returns
Small systems are greatly improved-with VAT path and tax exemption, you often save 20% of the
Investment costs and saves bureaucracy.
Redite calculation & LCOE: The classic key figure for economy is the internal interest foot
(Irr) or the amortization time. Many prosumers strive for <10 years of amortization. Thanks to high
Electricity prices 2022/23 fell real amortization times: PV systems in DE, without storage, often 5–8 years,
With memory 8–12 years (memory is primarily worthwhile and for self -sufficiency, less purely economical).
Small systems (balcony) can even <3 years, depending on the funding. Fraunhofer ise gives
regular electricity costs: photovoltaics on residential buildings in 2023 was approx. 7–12 ct/
kWh (over 20 years calculated) - significantly below the household electricity prices of 30+ ct. Is called:
Self -produced solar power is about a third as expensive as purchased. That also justifies
Investments in control technology: If you can increase the benefits for a few cent production costs (savings per kWh = network price - stand costs), it is worth it
itself. Out of investor perspective, PV projects are expected with returns of 5–8% p.a.; For cooperatives
If you assume longer capital loans, it is a safe return. Soft facts (increase in value
Immobilien, image gain due to sustainability, security of care) are added, but are in
often not taken into account the pure return.
Roi of AI integration: There are still little hard numbers for this, but qualitatively: AI can
Lift the operating efficiency, for example through better forecasts (fewer safety margins, i.e.
Use memory of optimal ones), which can mean a few percent more self -consumption per year. If
For example, self -consumption rate from 70% to 80% increases thanks to AI, and you have 10,000 kWh of production, are
The 1,000 kWh more, ergo € 300 more savings a year - not trivial. In larger systems (Microgrid
With many assets) AI algorithms can even do peak shaving, which is expensive
saves. A AI lighthouse project in DE (AI4Grids) has shown that AI-based network operations
By better forecast and control, protects the network from overload and more renewable
can be integrated. Transferred to business administration: avoiding
Network overload or inefficient circuits saves costs (maintenance, failure, etc.). For an SME that would mean that
For example, KI prevents an expensive machine failure - use indirectly through forward -looking maintenance.
You can also start: What does Fluxibri vs. Suppose a Fluxibri installation
costs € 2,000 once. If it brings € 200 optimization per year (savings, revenues,
or avoided costs), then this is amortized after 10 years - that's roughly the
The order of magnitude that many strive for. In fact, in the examples mentioned above, there were often often
Savings in the high three-digit € area per year through smart management. With
The lever is greater. Therefore, the AI integration can be
See multiplier of the PV utility: maybe +10–20% efficiency or self-sufficiency. At short
Margen can be crucial.
Brief funding landscape: In addition to feed-in tariffs, there are increased investment grants (federal and
State programs for memory, wall boxes, load management) and cheap loans (KfW, Green
Loans). Tax funding instruments such as those mentioned above are almost indirect
Economy booster. The bottom line was that the use of self -flow was historically a secondary aspect, today is
You a load -bearing business model. With AI and flexibility (saving, pushing consumption)
This model scalable - on small and large.
Technical depth: interfaces, control, architecture, energy flows, storage, edge operations
System architecture Fluxibri: Fluxibri consists of distributed nodes (nodes) that on site on a
Calculators (e.g. mini-PC, server or embedded device) run. Every knot is part of a federated one
Network, but can work autonomously (edge) if there is no connection. Software side is
Fluxibri modular built: There are microservices (mostly written in GO) that via GrPC/HTTP
Communicate with each other. The main modules are e.g. the energy manager that collects measured values
And actuators controls, and the AI orchestrator module that loads AI models and processes inquiries.
These services run in containers, which is independent of platform (on Linux-based IoT devices
As well as on cloud VMS, although Cloud should be avoided). The architecture is based
Modern IoT-Edge designs: lightweight containers, OTA updates, pub/sub for sensor streams,
etc. data storage is done locally - for example, Fluxibri holds a time series database (e.g.
InfluxDB or a light embedded db) in which the past consumption and generation values
be saved. These can be used for AI training (learning methods) to
Learning system signature.
Interfaces: So that Fluxibri can talk to various devices, it supports common protocols in
Energy sector: Modbus (RTU/TCP) for inverters, battery systems, smart meters; MQTT for
IoT sensors/actuators; Http/rest or web socket for modern devices (e.g. many wall boxes or
Heat pumps have residual APIs). Standards such as Openadr, OCPP are also considered
- OCPP (Open Charge Point Protocol) for charging stations could be relevant if Fluxibri
Controls loading processes. The Energy Manager abstracts the devices in a device-model layer:
Each device (PV-inverter, memory, consumer group) is used as an object with certain attributes
(Performance, status, setpoints). Translate drivers plugins between these object methods
and the actual device (e.g. SMA inverter via Modbus function codes). New interfaces
can be added; Thanks to Open Source, some community members already have integrations
contributed (e.g. for specific home automation systems). Fluxibri itself offers on a higher level
Also to the outside: a residual API allows status to be queried or tax commands
to be submitted (e.g. via smartphone app). MQTT can also be used to externally e.g.
Provide visualization dashboards with data.
Control logic: The heart of Fluxibri is the intelligent control of the energy flow. Different to
Simple regulations (such as classic battery inverters, the shops after fixed threshold values/
unloading), Fluxibri uses a predictive approach. Methods used include Machine Learning
For forecasts (weather, consumption) and optimization algorithms (linear programming,
heuristic approaches) for the application planning. First, the system forecasts short to medium term:
For example, 24h PV production (based on weather forecast and possibly historical patterns) and 24h load
(Based on weekdays, calendars, user behavior). Then an optimizer, such as memory, calculates
Load shift and feeding/cover are optimally controlled in terms of cost technology and targeted.
Goals can be: maximum self -sufficiency, minimal costs, certain comfort conditions (e.g. space
Keep warm) or combinations of it - these can be configured. In real time one takes place
Fine control: Fluxibri checks the deviations every few seconds (e.g. clouds suddenly darkens
Sun -> Forecast deviation) and reacts with adaptive rules (e.g. adapting battery discharge).
The system is event -controlled: If a large consumer switches on, the logic will be immediately
Triggered to decide whether to step in or network. AI is used e.g. in
Form of Reinforcement Learning, which is tested in some pilot projects: an agent learns
through simulation which control actions are optimal in the long term. However, that's in critical
Live systems tricky, so Fluxibri usually combines ML for forecast with robust regulatory logic
(which behaves conservatively in doubt).
Visualize and manage energy flows: a Fluxibri node continuously monitors the
Performance flows between components: PV -> memory (charging), PV -> Home consumption, memory ->
House, network -> House, PV -> Network etc. These rivers are recorded in performance (KW) and work (kWh),
So that at any time self -sufficient wheel (self -supply rate) and level of use (self -consumption rate)
are calculated. The visualization often shows arrow diagrams that move in real time, what for
User is understandable. Important technically: In three -phase systems, Fluxibri pays attention to it that
To adhere to crooked loads (in DE max. So e.g.
In the case of single -phase battery storage, control the performance call so that no phase is overloaded -
The quick measurement helps here. A network -parallel operation also requires compliance with standards
(see above): If, for example, frequency posture or 70%subscription is required, Fluxibri sticks to it by it
gives the in the inverter corresponding setpoints.
Storage technology: The most common memory shape are batteries (lithium ions, lithium iron phosphate etc.) in home storage. Fluxibri supports everyone who can be controlled. It can
Use strategies such as peak shaving (battery unloading when the load is impending), time-of-use
Optimization (use the memory in the case of variable tariffs in a targeted manner at times - still rarely in EU, but
Considerable with e.g. stock exchange prize tariffs), and of course emergency power function (hold reserve). Others too
Storage forms could be integrated: heat storage (boiler, heating buffer) or e-vehicles as memory (vehicle-to-grid)-the latter are still difficult, but technical
in principle feasible. Fluxibri’s modular approach allows an EV with bidirectional charger as
To integrate the memory-like device. It has to consider additional boundary conditions
(Battery wear, departure times of the car etc.). Come in the internationally considered concepts
In addition, microgrid memory (e.g. a central battery system for an entire quarter)-
Fluxibri could run at the level of such a memory or with overlay management
communicate.
EDGE-KI operation: Unlike Cloud-KI, which can scalate unlimited, EDGE-KI is Hardwarebest.
Fluxibri is a pragmatic way here: the AI models (e.g. voice models, image models) are
chosen so that they run on the available hardware. For a Raspberry Pi, these are about gpt -like models with a few billion parameters (quantized if necessary). For an industrial node with
GPU can be larger. It is important that the AI tasks are known to the energy system. E.g. if
An LLM request is due, Fluxibri knows that the CPU/GPU will pull 100 W for the next seconds. In
Small systems may even be prioritized briefly when there is user interaction (electricity
Brief from battery for it). In EDGE operation, data protection is also an advantage: all data
(Consumption patterns, chat inquiries, pictures of surveillance cameras etc.) remain locally, what legal
Requirements (GDPR) simplified and listed listening risks. In terms of architecture, a kiservice runs as a separate process, but which has Hooks from the energy manager. Example: the AI service wants
A model reloading (big download) - Fluxibri can make it, for example if the network
is not just busy. Or AI training starts automatically-Fluxibri puts it at a time when
A lot of PV performance is expected to avoid network cover. Such interactions between
Energy module and AI module are the unique selling point of Fluxibri: the interlinking of energy and data world.
Security and stability: Technically, the overall system must be robust for failures. Fluxibri
Implemented Failsafes: If e.g. the AI module crashes, the energy firing is not paralyzed-
If necessary, it continues on a simple regulation. Conversely, if sensors fail (none
Sunend data), a standard behavior (e.g. conservative battery is only half full to space for space for
suddenly to have the sun). The tax boxes are often Linux-based; It is recommended to do them with UPS to
operate (so that the system drives cleanly or initiates island operation).
Encryption: communication between nodes (e.g. if several Fluxibri nodes are
Exchange in a community) TLS is carried out. Firmware updates are also signed to
To prevent manipulation.
Integration into existing guidelines: in larger buildings or operations often exist
Energy management or building control systems (GLT/BMS). Fluxibri can either replace them or
get involved. For this it offers standard interfaces such as BACNET or REST API, so that a
Building calculator can specify certain setpoints. In a company, for example, a central
The guidance system set the priorities ("Please allow diesel generators as backup today"), while Fluxibri
including the fine control. A hierarchy is also architecturally conceivable: several
Fluxibri nodes (each unit has its own) report to a higher-level instance (community-node),
which then carries out coordination. This is relevant if you have a neighborhood memory that of
many households are used-then a master Fluxibri would have to decide how to distribute. Such
Architectures are tested in pilot projects; Internationally, one speaks of multi-agent system
For Microgrids, where each component is an agent with its own goals and a coordinator that
Overall optimum addiction.
In total, Fluxibris technical basis is designed to be highly adaptable (thanks to module plugins) and scalable from the mini-home to the community microgrid. The close coupling of
Energy control and AI tasks on an EDGE platform is innovative and demands
Interdisciplinary know-how-from power electronics to AI training. But this is exactly the appeal: it
a holistic system intelligence arises that lets electricity and data flow together (therefore
Also the name Fluxibri: flux = river). With this technical depth in the background, users can
It is certain that demanding algorithms run under the hood, which still simply externally
remain operable.
State of research International (Microgrids, Edge-KI, community
Energy) ....................................................................
Research institutes and pilot projects worldwide deal with the topics that Fluxibri practically
Transplates: Microgrids, Edge Computing/AI and Community Energy. Here is an overview:
Microgrids and resilience: Microgrids - local island networks decoupled from the main network - apply
as the key to resilient energy supply. The internationally sensational was about that
Brooklyn Microgrid in New York, where neighbors acted energy by blockchain (one of the
first peer-to-peer energy projects). The Karlsruhe Institute for
Technology (kit) dealt with urban microgrids. A study published in 2024 in nature
Sustainability showed that Microgrid's cities make more resistant to blackouts
If you also take social factors into account in addition to technology. Also in
Development regions are a hot topic: in many rural areas of Africa
Or Asia's solar battery microgrids are researched as an alternative to expensive network structure,
often with simple regulations. Here Ki is increasingly coming into play, for example load and generation
better predict because weather fluctuations and load changes are critical there.
International initiatives such as the IEEE Smart Village program combine microgrids with
Intelligent counters and basic AI for billing.
AI in networks and microgrids: Numerous projects examine AI methods for network control.
In Germany AI4Grids (2020–2023) was a lighthouse project in which Fraunhofer ISE and
Partners have developed AI algorithms for distribution networks and microgrids. Results
showed that AI can react faster, for example, by learning from patterns and
gives the network operator recommendations for action. Also, load forecasts via AI
improved (weather and consumption data were combined to make better predictions
achieve). There are similar initiatives internationally: programs are underway in the USA
Arpa-e, the AI to optimize microgrids (especially for military bases and
Use hospitals, because of resilience). A often cited example is the Tesla microgrid
Samoa-AI algorithms stabilize the supply of an archipelago almost full solar (this
is practically a commercial implementation of AI-supported microgrid). The results are
promising: less diesel backup necessary, more stable frequency attitude, better use of the
Storage-all thanks to AI-controlled inverter and load controller.
Community Energy and social aspects: in Europe and beyond you see one
Growing number of energy cooperatives and community energy projects. According to a
In 2022 there was an investigation over 9,000 energy communities in the EU, trend
Rising. These communities rarely use high-tech AI; Often it is classic PV/
Wind projects with joint administration. But the potential for AI is great - for example
to divide electricity and optimally within a community. Research projects such as
Rescoop plus (EU) or national programs in NL, DK etc.
Platforms (partly with AI analysis) facilitate the exchange in Energy Communities. The EUENERGY Communities Repository collects Best Practices, some of them are already using
Algorithms, e.g. to enable peak sharing (a community battery memory that means
AI decides which budget is getting excess). Social acceptance studies (e.g.
at the University of Leuven) show that citizen communities are positive about AI solutions,
If you are transparent and common good - what does open source and
Co -determination are estimated, proprietary blackbox is rather distrust.
Catastrophic island.
Sector coupling & KI: International also the coupling of electricity, heat, mobility in
the focus. AI is used to optimize across sectors: e.g. in Denmark
Project that feeds the wind power surplus via heat pumps into district heating networks - AI regulates
Optimal when thousands of heating pumps should start to use wind peaks. Such
Cross-domain-KIS require wide data and robust models. Fluxibri is currently primarily up
Electricity focused, but the concepts could be expanded. Similar research work is available in
E-Mobility area: Smart Charging Algorithms with AI (such as deep Reinforcement Learning, that
learn how fleet vehicles are optimal to load without stressing a network). These findings
flow indirectly into systems such as Fluxibri, which can also manage EV charging points.
To use scientific studies: In addition to technical feasibility, there are
Investigations on the benefits of KI & Microgrids. A report by Clean Air Task Force
emphasizes that energy communities offer broad advantages - ecological, economical, social
. AI can potentiate these benefits by e.g. reducing electricity invoices and
Energy poverty addressed (for example by personalized savings tips or automatic
Efficiency optimization per household). Security: Decentralized AI systems can
Reduce vulnerability; A diverse distributed system is more difficult to chop than a
centralized. However, for example, a building magazine article warns that microgrids with AI
Improving resilience and sustainability, but initially have high costs and do not
Have it justified by savings - here is usually necessary for funding, at least
at the beginning.
In summary, the state of research is quite far: the building blocks-AI forecast,
Last -controlled microgrids, communities - are all internationally tested. What is often still missing is that
Integration into a user -friendly product. Here Fluxibri is almost positioned as a real laboratory that combines the latest knowledge and transfers it into practice. Through the cooperative
And open source nature can quickly benefit from new research results. For example,
If a university presents a better load forecast algorithm, it could implement it in Fluxibri
will be and would benefit all users. In a way, Fluxibri closes the circle between theory
And practice: The vision of a democratized, intelligent energy supply is in small
Realized the scale while laboratories all over the world refine the tools. Fluxibri grabs this
Tools on - and in turn provides experience that researchers can help their models too
improve.

# # Technophilosophical perspectives on Fluxibri

Fluxibri’s engineering choices echo contemporary debates in philosophy of technology. The platform couples local solar microgrids with community-owned AI and therefore touches questions of sovereignty, energy ethics, convivial tools, and post-growth imaginaries. The following perspectives summarise how Fluxibri aligns with, and occasionally challenges, leading theorists.

# ## Resilience and local sovereignty

Fluxibri roots autonomy in local infrastructure: federated nodes, cooperative ownership models, and on-site energy generation turn “energy self-sufficiency to digital sovereignty” into practice.[^6] This approach resonates with Yuk Hui’s call for technodiversity—technologies should be shaped by local cosmologies rather than imposed as a universal stack[^7]—and contrasts with Benjamin Bratton’s description of vertically integrated cloud platforms that erode classical sovereignty.[^8] By shrinking the scale of control to municipalities or associations, Fluxibri sketches an alternative to the planetary cloud stack. Latour reminds us that “technology is society made durable”;[^9] Fluxibri therefore relies on community governance and knowledge transfer so that responsibility for the resilient microgrid is distributed rather than outsourced.

# ## Energy ethics and sufficiency

Kate Crawford frames AI as an energy-intensive industry layered on extraction of power, data, and minerals; she estimates that state-of-the-art assistants already approach the daily demand of tens of thousands of households.[^10] The Australian Senate likewise warns that unchecked generative AI could rival national grids.[^11] Fluxibri answers by wiring the orchestrator to an energy budget: power-hungry jobs are postponed until surplus PV is available, and the scheduler halts workloads once the budget is exhausted.[^12] Edge deployment trims backhaul traffic and reduces the embodied emissions of central data centres,[^13][^14] yet decentralisation must confront the hardware multiplication highlighted by Limits researchers.[^15] Sufficiency therefore depends on pairing Fluxibri’s automation with social norms that prioritise purposeful workloads.

# ## Human–machine relations and digital autonomy

Running language models and retrieval locally lets NGOs and citizen labs keep sensitive data inside their own walls while still benefiting from AI tooling.[^6] Ivan Illich would describe such a system as a convivial tool—technology that users can understand, repair, and adapt without surrendering agency.[^16] Fluxibri’s roadmap emphasises human oversight (e.g., manual overrides, cooperative governance) so that automation augments rather than replaces local judgement.[^17] Latour’s insistence that technical artefacts are woven into networks of relations[^9] appears here as temporal pacing: if the sun is absent, the assistant slows down, reminding operators that natural rhythms constrain machine usage. The result is an intentional, context-aware partnership between people and AI.

# ## Technological justice and post-growth strategies

Crawford’s critique of AI as planetary extraction underscores how current value chains centralise profits while exporting ecological and social costs.[^10] Fluxibri flips that pattern by lowering entry barriers (commodity hardware, open-source stack) and keeping savings within the community that generated the energy.[^6] Cooperative financing, shared ownership, and local data custody align with policy questions on how municipalities can retain the surplus created by digitalisation.[^17] Post-growth theorists like Illich argue that beyond certain thresholds, energy abundance undermines equity rather than enhancing it;[^18] Fluxibri bakes “enoughness” into its scheduling and does not chase limitless throughput. Growth is measured in resilience and community benefit, not in ever-larger clusters.

# ## Technology in the Anthropocene and post-digital cultures

Bruno Latour’s invitation to “land on Earth” in the Anthropocene poses the challenge of integrating technological systems with ecological cycles instead of abstracting them away.[^19] Fluxibri materialises this by binding AI orchestration to weather telemetry, PV production, and household demand, making the material cost of computation visible.[^12] Hui’s cosmotechnics further suggests that technological practice should mirror local moral orders;[^7] Fluxibri nodes can be tuned with community-specific prompts, dialects, and decision rules rather than shipping a one-size-fits-all assistant. In post-digital cultures—where digital tech is mundane—the platform encourages contextual reuse of AI for education, cultural memory, or civic services chosen by the community itself.[^17]

# ## Critical counterpoints and ambivalences

Distributed edge systems risk fragmentation, duplicated hardware, and higher lifecycle footprints if devices are not maintained for the long haul.[^15] Efficiency gains can backfire when cheap solar surplus tempts users to spin up frivolous workloads—a rebound effect documented in edge-computing studies.[^15] Moreover, local autonomy still depends on global supply chains for PV modules, batteries, and semiconductors; equitable access requires training, funding, and right-to-repair policies. Fluxibri should therefore be paired with social programmes that ensure skills transfer, transparent automation, and democratic oversight.

# ## Synthesis

Taken together, the technophilosophical lens shows Fluxibri as more than an engineering stack. It operationalises notions of technodiversity, energy sufficiency, convivial tools, and post-growth governance while acknowledging the limits raised by critical scholarship. The project offers a concrete test-bed for ideas from Hui, Crawford, Bratton, Latour, Illich, and others—and invites communities to co-design technology that is resilient, just, and ecologically situated.

# # sources, studies, references {#sources}
[^1]: BDEW – [Artificial Intelligence for the Energy Industry](https://www.bdew.de/energie/digitalisierung/kuenstliche-intelligenz-fuer-die-energiewirtschaft/)
[^2]: MPK – [Digital sovereignty through AI (13.03.2025)](https://www.egovernment.de/mpk-digitale-souveraenitaet-durch-ki-a-b0b795a494c9994c4e90ae412495c180/)
[^3]: ADAC – [Is a balcony power plant worthwhile?](https://www.adac.de/rund-ums-haus/energie/versorgung/balkonkraftwerk/)
[^4]: [Boom with consequences: Artificial intelligence is an energy guzzler](https://www.ingenieur.de/fachmedien/vdi-energie-umwelt/energie-vdi-energie-umwelt/digitalisierung/boom-mit-folgenkuenstliche-intelligenz-ist-ein-energiefresser/)
[^5]: [FAQ: Tax relief for photovoltaic systems – Energie-Fachberater](https://www.energie-fachberater.de/news/steuerbefreiung-fuer-photovoltaik-anlagen-bis-30-kw-ab-2023.php)
[^6]: Fluxibri Core – [Fluxibri PV concept (local sovereignty section)](https://github.com/mfahsold/fluxibri_core/blob/88e875733d34f4ece85e885b3c78c9ecbb769428/docs/business/community_pv/Fluxibri_PV_Concept_Paper_EN.md#L8-L16)
[^7]: Victor H. Gonzalez – [The Cosmotechnics of Yuk Hui](https://www.victorhg.com/en/post/the-cosmotechnics-of-yuk-hui)
[^8]: Benjamin H. Bratton – [The Stack (excerpt)](http://cast.b-ap.net/wp-content/uploads/sites/31/2015/09/Bratton1.pdf)
[^9]: Dylan Thomas Doyle – [Defining Technology. Why AI Ethics Must Turn to its History](https://dylantdoyle.medium.com/defining-technology-1ffa92fabdee)
[^10]: Kate Crawford – [Environmental Brief: AI, Energy, and Extraction](https://www.bowdoin.edu/hastings-ai-initiative/resources/initiative-created-resources/environmental-brief.pdf)
[^11]: Parliament of Australia – [Impacts of AI on the environment](https://www.aph.gov.au/Parliamentary_Business/Committees/Senate/Adopting_Artificial_Intelligence_AI/AdoptingAI/Report/Chapter_6_-_Impacts_of_AI_on_the_environment)
[^12]: Fluxibri Core – [Energy-budget orchestration example](https://github.com/mfahsold/fluxibri_core/blob/88e875733d34f4ece85e885b3c78c9ecbb769428/docs/business/community_pv/Fluxibri_PV_Concept_Paper_EN.md#L54-L62)
[^13]: EdgeIR – [How edge computing can improve sustainability](https://www.edgeir.com/how-edge-computing-can-improve-sustainability-20231004)
[^14]: SNÜC – [Edge Computing and Sustainability: Reducing Carbon Footprints](https://snuc.com/blog/edge-computing-and-sustainability/)
[^15]: Tocze et al. – [The Dark Side of Cloud and Edge Computing: An Exploratory Study](https://computingwithinlimits.org/2022/papers/limits22-final-Tocze.pdf)
[^16]: Ivan Illich – [Tools are intrinsic to social relationships](https://www.goodreads.com/quotes/11668325-tools-are-intrinsic-to-social-relationships-an-individual-relates-himself)
[^17]: Fluxibri Core – [Fluxibri PRD questions (digital sovereignty focus)](https://github.com/mfahsold/fluxibri_core/blob/88e875733d34f4ece85e885b3c78c9ecbb769428/docs/plans/fluxibri_prd_questions.md#L47-L55)
[^18]: Ivan Illich – [Energy and Equity](https://blogs.ubc.ca/landscapesofenergy/files/2010/11/ivan-illich-energy_and_equity.pdf)
[^19]: Bruno Latour – [Down to Earth (excerpts)](https://stroudradicalreading.com/wp-content/uploads/2019/04/latourdowntoearthexcerpts.pdf)
